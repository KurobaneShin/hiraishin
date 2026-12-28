package reclaim

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/dispatch"
	"github.com/KurobaneShin/hiraishin/internal/ledger"
)

const (
	ActionKeep    = "keep"
	ActionRemove  = "remove"
	ActionRemoved = "removed"
	ActionFailed  = "failed"

	orcaTimeout = 2 * time.Minute
)

var terminalStates = map[string]bool{ledger.JobCompletedState: true, ledger.JobFailedState: true, ledger.JobCancelledState: true}

type Item struct {
	Path   string `json:"path"`
	JobID  string `json:"job_id,omitempty"`
	Action string `json:"action"`
	Reason string `json:"reason"`
	Bytes  int64  `json:"bytes,omitempty"`
}

type Report struct {
	Orca      string   `json:"orca"`
	Warnings  []string `json:"warnings"`
	Worktrees []Item   `json:"worktrees"`
	Logs      []Item   `json:"logs"`
}

type Options struct {
	DataDir string
	Cutoff  time.Time
	Apply   bool
	Jobs    func(context.Context) ([]ledger.JobRow, error)
}

type use struct {
	activeJob string
	updated   time.Time
}

type snapshot struct {
	jobs    []ledger.JobRow
	uses    map[string]use
	procs   map[string]int
	orca    []dispatch.OrcaWorktree
	ids     map[string]string
	pinned  map[string]bool
	orcaErr error
	cut     bool
}

func ancestors(dir string, visit func(string)) {
	for {
		visit(dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

func resolve(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

func take(ctx context.Context, o Options) (snapshot, error) {
	jobs, err := o.Jobs(ctx)
	if err != nil {
		return snapshot{}, err
	}
	s := snapshot{jobs: jobs, uses: map[string]use{}, procs: processDirs(), ids: map[string]string{}, pinned: map[string]bool{}}
	for _, j := range jobs {
		ancestors(resolve(j.WorktreePath), func(dir string) {
			u := s.uses[dir]
			if !terminalStates[j.State] {
				u.activeJob = j.ID
			}
			if j.UpdatedAt.After(u.updated) {
				u.updated = j.UpdatedAt
			}
			s.uses[dir] = u
		})
	}
	orcaCtx, cancel := context.WithTimeout(ctx, orcaTimeout)
	defer cancel()
	list, err := dispatch.ListOrcaWorktrees(orcaCtx, "--limit", "10000")
	if err != nil {
		s.orcaErr = err
		return s, nil
	}
	s.cut = list.Truncated
	for _, w := range list.Worktrees {
		if w.HostID != "" && w.HostID != "local" {
			continue
		}
		w.Path = resolve(w.Path)
		s.orca = append(s.orca, w)
		s.ids[w.Path] = cmp.Or(s.ids[w.Path], w.ID)
		if w.IsPinned {
			ancestors(w.Path, func(dir string) { s.pinned[dir] = true })
		}
	}
	return s, nil
}

func processDirs() map[string]int {
	dirs := map[string]int{}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return dirs
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		cwd, err := os.Readlink(filepath.Join("/proc", e.Name(), "cwd"))
		if err != nil {
			continue
		}
		ancestors(cwd, func(dir string) { dirs[dir] = pid })
	}
	return dirs
}

func (s snapshot) candidates() []string {
	var paths []string
	for _, j := range s.jobs {
		paths = append(paths, j.WorktreePath)
	}
	for _, w := range s.orca {
		paths = append(paths, w.Path)
	}
	for i, p := range paths {
		paths[i] = resolve(p)
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

type scanner struct {
	o     Options
	repos map[string]repo
	rep   *Report
}

func (sc scanner) repo(ctx context.Context, common string) repo {
	r, ok := sc.repos[common]
	if !ok {
		var warning string
		r, warning = openRepo(ctx, common)
		sc.repos[common] = r
		if warning != "" {
			sc.rep.Warnings = append(sc.rep.Warnings, warning)
		}
	}
	return r
}

func (sc scanner) classify(ctx context.Context, s snapshot, c checkout, err error) Item {
	u := s.uses[c.root]
	f := facts{ActiveJob: u.activeJob, JobUpdated: u.updated, Pinned: s.pinned[c.root], PID: s.procs[c.root]}
	if err == nil {
		err = c.readUse(&f)
	}
	if err == nil && inUse(f, sc.o.Cutoff) == "" {
		err = c.readWork(ctx, func() repo { return sc.repo(ctx, c.common) }, &f)
	}
	if err != nil {
		f.GitError = err.Error()
	}
	remove, reason := decide(f, sc.o.Cutoff)
	item := Item{Path: c.root, Action: ActionKeep, Reason: reason}
	if remove {
		item.Action = ActionRemove
	}
	return item
}

func (sc scanner) remove(ctx context.Context, path string, orcaAtStart bool) Item {
	failed := func(err error) Item { return Item{Path: path, Action: ActionFailed, Reason: err.Error()} }
	s, err := take(ctx, sc.o)
	if err != nil {
		return failed(err)
	}
	if orcaAtStart && s.orcaErr != nil {
		return failed(fmt.Errorf("orca stopped answering, pins unknown: %w", s.orcaErr))
	}
	c, err := locate(ctx, path)
	item := sc.classify(ctx, s, c, err)
	if item.Action != ActionRemove {
		return item
	}
	if id := s.ids[c.root]; id != "" {
		orcaCtx, cancel := context.WithTimeout(ctx, orcaTimeout)
		defer cancel()
		err = dispatch.RemoveOrcaWorktree(orcaCtx, id)
	} else {
		_, err = gitOut(ctx, c.common, "worktree", "remove", c.root)
	}
	if err != nil {
		return failed(err)
	}
	if _, err := os.Lstat(c.root); !errors.Is(err, fs.ErrNotExist) {
		return failed(errors.New("removal reported success but the directory is still there"))
	}
	item.Action = ActionRemoved
	return item
}

func Run(ctx context.Context, o Options) (Report, error) {
	rep := Report{Orca: "ok", Warnings: []string{}, Worktrees: []Item{}, Logs: []Item{}}
	s, err := take(ctx, o)
	if err != nil {
		return rep, err
	}
	if s.orcaErr != nil {
		rep.Orca = "unavailable, using the ledger only and no pins: " + s.orcaErr.Error()
	}
	if s.cut {
		rep.Warnings = append(rep.Warnings, "orca returned a truncated worktree list")
	}
	sc := scanner{o: o, repos: map[string]repo{}, rep: &rep}
	seen, listed := map[string]bool{}, map[string]bool{}
	queue := s.candidates()
	for i := 0; i < len(queue); i++ {
		if _, err := os.Stat(queue[i]); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		c, err := locate(ctx, queue[i])
		if err == nil && !listed[c.common] {
			listed[c.common] = true
			siblings, err := worktrees(ctx, c.common)
			if err != nil {
				rep.Warnings = append(rep.Warnings, err.Error())
			}
			queue = append(queue, siblings...)
		}
		if seen[c.root] || c.main() {
			continue
		}
		seen[c.root] = true
		item := sc.classify(ctx, s, c, err)
		if item.Action == ActionRemove {
			bytes := size(c.root)
			if o.Apply {
				item = sc.remove(ctx, c.root, s.orcaErr == nil)
			}
			if item.Action != ActionKeep {
				item.Bytes = bytes
			}
		}
		rep.Worktrees = append(rep.Worktrees, item)
	}
	slices.SortFunc(rep.Worktrees, func(a, b Item) int { return strings.Compare(a.Path, b.Path) })
	rep.Logs = logs(o, s.jobs)
	return rep, nil
}

func logs(o Options, jobs []ledger.JobRow) []Item {
	items := []Item{}
	for _, j := range jobs {
		if j.ID == "" || j.ID != filepath.Base(j.ID) || strings.HasPrefix(j.ID, ".") {
			continue
		}
		dir := filepath.Join(o.DataDir, "jobs", j.ID)
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		item := Item{Path: dir, JobID: j.ID, Action: ActionKeep}
		switch {
		case !terminalStates[j.State]:
			item.Reason = "job is " + j.State
		case !j.UpdatedAt.Before(o.Cutoff):
			item.Reason = "job ended " + j.UpdatedAt.UTC().Format(time.DateOnly) + ", after the cutoff"
		case alive(dir):
			item.Reason = "an attempt process is still alive"
		default:
			item.Action, item.Bytes = ActionRemove, size(dir)
			item.Reason = j.State + " since " + j.UpdatedAt.UTC().Format(time.DateOnly)
		}
		if o.Apply && item.Action == ActionRemove {
			if err := os.RemoveAll(dir); err != nil {
				item.Action, item.Reason = ActionFailed, err.Error()
			} else {
				item.Action = ActionRemoved
			}
		}
		items = append(items, item)
	}
	return items
}

func alive(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.IsDir() && dispatch.Alive(filepath.Join(dir, e.Name())) })
}

func size(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
