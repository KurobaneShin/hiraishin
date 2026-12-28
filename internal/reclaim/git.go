package reclaim

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const fetchTimeout = 60 * time.Second

var redirectingEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"}

func git(ctx context.Context, dir string, argv ...string) (string, int, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, argv...)...)
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(redirectingEnv, name)
	}), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	out := strings.TrimRight(stdout.String(), "\n")
	if err == nil {
		return out, 0, nil
	}
	code := -1
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exit.ExitCode()
	}
	return out, code, fmt.Errorf("git %s: %s", argv[0], cmp.Or(strings.TrimSpace(stderr.String()), err.Error()))
}

func gitOut(ctx context.Context, dir string, argv ...string) (string, error) {
	out, _, err := git(ctx, dir, argv...)
	return out, err
}

type repo struct {
	def    string
	defErr error
}

func openRepo(ctx context.Context, common string) (repo, string) {
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	warning := ""
	if _, err := gitOut(fetchCtx, common, "fetch", "origin"); err != nil {
		cause, _, _ := strings.Cut(err.Error(), "\n")
		warning = fmt.Sprintf("fetch origin in %s failed, using the refs already here: %s", common, cause)
	}
	def, err := defaultBranch(ctx, common)
	return repo{def: def, defErr: err}, warning
}

func defaultBranch(ctx context.Context, common string) (string, error) {
	if ref, err := gitOut(ctx, common, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		return strings.TrimPrefix(ref, "refs/remotes/"), nil
	}
	var found []string
	for _, name := range []string{"origin/main", "origin/master"} {
		if _, err := gitOut(ctx, common, "rev-parse", "--verify", "--quiet", "refs/remotes/"+name); err == nil {
			found = append(found, name)
		}
	}
	if len(found) != 1 {
		return "", errors.New("cannot tell the default branch of origin (git remote set-head origin --auto)")
	}
	return found[0], nil
}

type checkout struct {
	root, gitDir, common string
}

func locate(ctx context.Context, dir string) (checkout, error) {
	out, err := gitOut(ctx, dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
	if err != nil {
		return checkout{root: dir}, err
	}
	lines := strings.Split(out, "\n")
	if len(lines) != 3 {
		return checkout{root: dir}, fmt.Errorf("unexpected rev-parse output %q", out)
	}
	return checkout{root: resolve(lines[0]), gitDir: resolve(lines[1]), common: resolve(lines[2])}, nil
}

func worktrees(ctx context.Context, common string) ([]string, error) {
	out, err := gitOut(ctx, common, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for field := range strings.SplitSeq(out, "\x00") {
		if p, ok := strings.CutPrefix(field, "worktree "); ok {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func (c checkout) main() bool { return c.gitDir != "" && c.gitDir == c.common }

func (c checkout) readUse(f *facts) error {
	_, err := os.Stat(filepath.Join(c.gitDir, "locked"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f.Locked = err == nil
	log, err := os.Stat(filepath.Join(c.gitDir, "logs", "HEAD"))
	if err != nil {
		return fmt.Errorf("no HEAD reflog, so idle time is unknown: %w", err)
	}
	f.HeadLog = log.ModTime()
	return nil
}

func (c checkout) readWork(ctx context.Context, open func() repo, f *facts) error {
	status, err := gitOut(ctx, c.root, "status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if status != "" {
		f.Changes = strings.Split(status, "\n")
		return nil
	}
	tracked, err := gitOut(ctx, c.root, "ls-files", "-v", "--stage", "-z")
	if err != nil {
		return err
	}
	for entry := range strings.SplitSeq(tracked, "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		if !ok || len(meta) < 8 {
			continue
		}
		if meta[0] == 'S' || meta[0] >= 'a' && meta[0] <= 'z' {
			f.Hidden = append(f.Hidden, path)
		}
		if meta[2:8] == "160000" {
			if _, err := os.Lstat(filepath.Join(c.root, path, ".git")); !errors.Is(err, fs.ErrNotExist) {
				f.Submodule = path
			}
		}
	}

	r := open()
	if r.defErr != nil {
		return r.defErr
	}
	f.Default = r.def
	if f.Merged, err = c.merged(ctx, r.def); err != nil {
		return err
	}
	if f.Orphan, err = c.orphan(ctx); err != nil {
		return err
	}
	return c.ignored(ctx, f)
}

func (c checkout) merged(ctx context.Context, def string) (bool, error) {
	_, code, err := git(ctx, c.root, "merge-base", "--is-ancestor", "HEAD", def)
	if code != 1 {
		return err == nil, err
	}
	merged, code, err := git(ctx, c.root, "merge-tree", "--write-tree", def, "HEAD")
	if code == 1 {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	want, err := gitOut(ctx, c.root, "rev-parse", "--verify", def+"^{tree}")
	return merged == want, err
}

func (c checkout) orphan(ctx context.Context) (string, error) {
	_, code, err := git(ctx, c.root, "symbolic-ref", "--quiet", "HEAD")
	if code != 1 {
		return "", err
	}
	log, err := gitOut(ctx, c.root, "reflog", "show", "--format=%H", "HEAD")
	if err != nil {
		return "", err
	}
	shas := strings.Fields(log)
	slices.Sort(shas)
	argv := append([]string{"rev-list", "--max-count=1"}, slices.Compact(shas)...)
	return gitOut(ctx, c.root, append(argv, "--not", "--branches", "--tags", "--remotes", "HEAD")...)
}

func (c checkout) ignored(ctx context.Context, f *facts) error {
	out, err := gitOut(ctx, c.root, "ls-files", "--others", "--ignored", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	for p := range strings.SplitSeq(out, "\x00") {
		if p == "" {
			continue
		}
		if cacheDirs[filepath.Base(p)] {
			if info, err := os.Lstat(filepath.Join(c.root, p)); err == nil && info.Mode()&fs.ModeSymlink != 0 {
				p += "/"
			}
		}
		f.Ignored = append(f.Ignored, p)
	}
	return nil
}
