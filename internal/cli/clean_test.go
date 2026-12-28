package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/ledger"
)

const fakeOrca = `#!/usr/bin/env bash
echo "$*" >> "$FAKE_ORCA/calls"
if [ -e "$FAKE_ORCA/down" ]; then echo "orca is not running" >&2; exit 1; fi
if [ "$2" = list ]; then cat "$FAKE_ORCA/list.json"; exit 0; fi
if [ "$2" = rm ]; then
  path="${4#id:repo::}"
  if [ -e "$FAKE_ORCA/fail" ] && [ "$(cat "$FAKE_ORCA/fail")" = "$path" ]; then echo "rm refused" >&2; exit 1; fi
  if [ -e "$FAKE_ORCA/hook" ]; then . "$FAKE_ORCA/hook"; fi
  exec git -C "$FAKE_ORCA_MAIN" worktree remove "$path"
fi
exit 1
`

type cleanFixture struct {
	*harness
	root, main, orca string
	jobs             int
	pinned           map[string]bool
	listed           []string
}

func newCleanFixture(t *testing.T) *cleanFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &cleanFixture{harness: newHarness(t), root: root, main: filepath.Join(root, "main"), orca: filepath.Join(root, "orca"), pinned: map[string]bool{}}
	f.now = time.Now()
	bin := filepath.Join(root, "bin")
	f.file(filepath.Join(bin, "orca-ide"), fakeOrca, 0o700)
	f.file(filepath.Join(f.orca, "list.json"), `{"result":{"worktrees":[],"truncated":false}}`, 0o600)
	for k, v := range map[string]string{
		"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"), "FAKE_ORCA": f.orca, "FAKE_ORCA_MAIN": f.main,
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull,
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(k, v)
	}
	seed := filepath.Join(root, "seed")
	f.git(root, "init", "-q", "-b", "main", seed)
	f.file(filepath.Join(seed, "README"), "one\n", 0o600)
	f.file(filepath.Join(seed, ".gitignore"), "node_modules\ndist/\n.env\nsecret.txt\ndata/\n", 0o600)
	f.git(seed, "add", "-A")
	f.git(seed, "commit", "-qm", "seed")
	f.git(root, "clone", "-q", "--bare", seed, filepath.Join(root, "origin.git"))
	f.git(root, "clone", "-q", filepath.Join(root, "origin.git"), f.main)
	return f
}

func (f *cleanFixture) file(path, body string, mode os.FileMode) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *cleanFixture) git(dir string, argv ...string) string {
	f.t.Helper()
	out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, argv...)...).CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", argv, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *cleanFixture) worktree(name string) string {
	f.t.Helper()
	wt := filepath.Join(f.root, "wt", name)
	f.git(f.main, "worktree", "add", "-q", "-b", name, wt, "origin/main")
	f.file(filepath.Join(wt, "node_modules", "pkg", ".env"), "x", 0o600)
	f.job(wt, 30*24*time.Hour, true)
	f.idle(wt)
	return wt
}

func (f *cleanFixture) idle(wt string) { f.headLog(wt, 30*24*time.Hour) }

func (f *cleanFixture) headLog(wt string, age time.Duration) {
	f.t.Helper()
	at := f.now.Add(-age)
	if err := os.Chtimes(filepath.Join(f.git(wt, "rev-parse", "--absolute-git-dir"), "logs", "HEAD"), at, at); err != nil {
		f.t.Fatal(err)
	}
}

func (f *cleanFixture) job(wt string, age time.Duration, cancelled bool) string {
	f.t.Helper()
	f.jobs++
	id := "job_" + strconv.Itoa(f.jobs)
	ts := f.now.Add(-age)
	evs := []ledger.Event{{JobID: id, TS: ts, Source: ledger.SourceCLI, Payload: ledger.JobQueued{Name: "n", Role: "default", WorktreePath: wt, Branch: "b", BriefPath: "/b.md", TerminalAdapter: "process"}}}
	if cancelled {
		evs = append(evs, ledger.Event{JobID: id, TS: ts, Source: ledger.SourceCLI, Payload: ledger.JobCancelled{By: "cli"}})
	}
	if err := f.engine().Ledger.Append(context.Background(), evs...); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *cleanFixture) register(wt string, pinned bool) {
	f.t.Helper()
	f.listed = append(f.listed, wt)
	f.pinned[wt] = pinned
	var rows []map[string]any
	for _, p := range f.listed {
		rows = append(rows, map[string]any{"id": "repo::" + p, "path": p, "hostId": "local", "isPinned": f.pinned[p]})
	}
	body, err := json.Marshal(map[string]any{"result": map[string]any{"worktrees": rows}})
	if err != nil {
		f.t.Fatal(err)
	}
	f.file(filepath.Join(f.orca, "list.json"), string(body), 0o600)
}

func (f *cleanFixture) logDir(id string) string {
	f.t.Helper()
	dir := filepath.Join(f.env.Getenv("HIRAISHIN_DATA_DIR"), "jobs", id)
	f.file(filepath.Join(dir, "attempt-1", "output.log"), "log", 0o600)
	return dir
}

func (f *cleanFixture) clean(want int, flags ...string) cleanDoc {
	f.t.Helper()
	out := f.run(want, append([]string{"clean", "--json"}, flags...)...)
	validate(f.t, "clean.schema.json", out)
	var doc cleanDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		f.t.Fatal(err)
	}
	return doc
}

func (f *cleanFixture) expect(doc cleanDoc, path, action, reason string) {
	f.t.Helper()
	for _, it := range append(doc.Worktrees, doc.Logs...) {
		if it.Path == path {
			if it.Action != action || !strings.Contains(it.Reason, reason) {
				f.t.Errorf("%s: %s (%s), want %s (%s)", path, it.Action, it.Reason, action, reason)
			}
			return
		}
	}
	f.t.Errorf("%s not listed: %+v", path, doc)
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	return err == nil
}

func TestCleanKeepReasons(t *testing.T) {
	const month = 30 * 24 * time.Hour
	commit := func(f *cleanFixture, wt, name string) {
		f.file(filepath.Join(wt, name), "work\n", 0o600)
		f.git(wt, "add", name)
		f.git(wt, "commit", "-qm", name)
	}
	cases := []struct {
		name, reason string
		change       func(f *cleanFixture, wt string)
	}{
		{"active job", "still active", func(f *cleanFixture, wt string) { f.job(wt, month, false) }},
		{"active job in a subdirectory", "still active", func(f *cleanFixture, wt string) { f.job(filepath.Join(wt, "sub"), month, false) }},
		{"git locked", "git worktree lock", func(f *cleanFixture, wt string) { f.git(f.main, "worktree", "lock", wt) }},
		{"orca pinned", "pinned in Orca", func(f *cleanFixture, wt string) { f.register(wt, true) }},
		{"process inside", "is running inside it", func(f *cleanFixture, wt string) {
			sleep := exec.CommandContext(context.Background(), "sleep", "60")
			sleep.Dir = wt
			if err := sleep.Start(); err != nil {
				f.t.Fatal(err)
			}
			f.t.Cleanup(func() { _ = sleep.Process.Kill(); _ = sleep.Wait() })
		}},
		{"recent HEAD", "HEAD moved", func(f *cleanFixture, wt string) { f.headLog(wt, time.Hour) }},
		{"recent job", "a job used it", func(f *cleanFixture, wt string) { f.job(wt, time.Hour, true) }},
		{"untracked file", "uncommitted changes: ?? new", func(f *cleanFixture, wt string) { f.file(filepath.Join(wt, "new"), "x", 0o600) }},
		{"modified file", "uncommitted changes:  M README", func(f *cleanFixture, wt string) { f.file(filepath.Join(wt, "README"), "two\n", 0o600) }},
		{"skip-worktree", "skip-worktree or assume-unchanged file: README", func(f *cleanFixture, wt string) {
			f.git(wt, "update-index", "--skip-worktree", "README")
			f.file(filepath.Join(wt, "README"), "hidden\n", 0o600)
		}},
		{"assume-unchanged", "skip-worktree or assume-unchanged file: README", func(f *cleanFixture, wt string) {
			f.git(wt, "update-index", "--assume-unchanged", "README")
			f.file(filepath.Join(wt, "README"), "hidden\n", 0o600)
		}},
		{"checked-out submodule", "checked-out submodule dep", func(f *cleanFixture, wt string) {
			f.git(wt, "-c", "protocol.file.allow=always", "submodule", "add", "-q", filepath.Join(f.root, "origin.git"), "dep")
			f.git(wt, "commit", "-qm", "dep")
			f.git(wt, "push", "-q", "origin", "HEAD:main")
			f.idle(wt)
		}},
		{"unmerged commit", "not merged into origin/main", func(f *cleanFixture, wt string) {
			commit(f, wt, "feature")
			f.idle(wt)
		}},
		{"orphaned detached commit", "only this worktree reaches", func(f *cleanFixture, wt string) {
			f.git(wt, "checkout", "-q", "--detach")
			commit(f, wt, "lost")
			f.git(wt, "checkout", "-q", "--detach", "origin/main")
			f.idle(wt)
		}},
		{"detached work before returning to the branch", "only this worktree reaches", func(f *cleanFixture, wt string) {
			f.git(wt, "checkout", "-q", "--detach")
			commit(f, wt, "lost")
			f.git(wt, "checkout", "-q", "a")
			f.idle(wt)
		}},
		{"empty commit on a detached HEAD", "only this worktree reaches", func(f *cleanFixture, wt string) {
			f.git(wt, "checkout", "-q", "--detach")
			f.git(wt, "commit", "-q", "--allow-empty", "-m", "notes")
			f.idle(wt)
		}},
		{"stopped rebase with an autostash", "holds rebase-merge", func(f *cleanFixture, wt string) {
			commit(f, wt, "one")
			f.git(wt, "push", "-q", "origin", "HEAD:main")
			f.file(filepath.Join(wt, "README"), "hours of edits\n", 0o600)
			f.git(wt, "-c", "sequence.editor=sed -i 1ibreak", "rebase", "-q", "-i", "--autostash", "HEAD~1")
			if status := f.git(wt, "status", "--porcelain"); status != "" {
				f.t.Fatalf("status = %q, want the edits hidden in the autostash", status)
			}
			f.idle(wt)
		}},
		{"repository in a build directory", "another git repository is inside it: dist/", func(f *cleanFixture, wt string) {
			f.git(wt, "clone", "-q", filepath.Join(f.root, "origin.git"), "dist")
		}},
		{"linked worktree in a dependency directory", "another git repository is inside it: node_modules/inner/", func(f *cleanFixture, wt string) {
			f.git(f.main, "worktree", "add", "-q", "-b", "inner", filepath.Join(wt, "node_modules", "inner"), "origin/main")
		}},
		{"cache name inside other ignored data", "not a known cache: data/", func(f *cleanFixture, wt string) {
			f.file(filepath.Join(wt, "data", "dist", "labels.csv"), "x", 0o600)
		}},
		{"unknown ignored file", "not a known cache: secret.txt", func(f *cleanFixture, wt string) { f.file(filepath.Join(wt, "secret.txt"), "x", 0o600) }},
		{"env file", "environment file .env", func(f *cleanFixture, wt string) { f.file(filepath.Join(wt, ".env"), "x", 0o600) }},
		{"env file in a build directory", "environment file dist/.env", func(f *cleanFixture, wt string) { f.file(filepath.Join(wt, "dist", ".env"), "x", 0o600) }},
		{"git error", "git: git status", func(f *cleanFixture, wt string) {
			f.file(filepath.Join(f.git(wt, "rev-parse", "--absolute-git-dir"), "index"), "garbage", 0o600)
		}},
		{"no default branch", "default branch of origin", func(f *cleanFixture, _ string) { f.git(f.main, "remote", "remove", "origin") }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newCleanFixture(t)
			wt := f.worktree("a")
			f.expect(f.clean(0), wt, "remove", "merged into origin/main")
			tt.change(f, wt)
			f.expect(f.clean(0, "--apply"), wt, "keep", tt.reason)
			if !exists(t, wt) {
				t.Error("kept worktree was removed")
			}
		})
	}
}

func TestCleanKeepsMainCheckout(t *testing.T) {
	f := newCleanFixture(t)
	f.job(f.main, 30*24*time.Hour, true)
	f.idle(f.main)
	doc := f.clean(0, "--apply")
	if len(doc.Worktrees) != 0 || !exists(t, f.main) {
		t.Errorf("main checkout: listed %+v, exists %v", doc.Worktrees, exists(t, f.main))
	}
}

func TestCleanFindsWorktreesOfAKnownRepository(t *testing.T) {
	f := newCleanFixture(t)
	f.job(f.main, 30*24*time.Hour, true)
	wt := filepath.Join(f.root, "wt", "by-hand")
	f.git(f.main, "worktree", "add", "-q", "-b", "by-hand", wt, "origin/main")
	f.idle(wt)
	f.expect(f.clean(0, "--apply"), wt, "removed", "merged into origin/main")
	if exists(t, wt) {
		t.Error("worktree still there")
	}
}

func TestCleanFetchesOnlyForWorktreesThatCouldGo(t *testing.T) {
	f := newCleanFixture(t)
	wt := f.worktree("a")
	f.git(f.main, "remote", "set-url", "origin", filepath.Join(f.root, "missing.git"))
	if doc := f.clean(0); len(doc.Warnings) != 1 || strings.Contains(doc.Warnings[0], "\n") {
		t.Fatalf("idle worktree: warnings = %q, want one single-line fetch warning", doc.Warnings)
	}
	f.headLog(wt, time.Hour)
	if doc := f.clean(0); len(doc.Warnings) != 0 {
		t.Errorf("recent worktree was fetched: %q", doc.Warnings)
	}
	f.idle(wt)
	f.file(filepath.Join(wt, "new"), "x", 0o600)
	if doc := f.clean(0); len(doc.Warnings) != 0 {
		t.Errorf("dirty worktree was fetched: %q", doc.Warnings)
	}
}

func TestCleanTextSummarisesLogs(t *testing.T) {
	f := newCleanFixture(t)
	for range 3 {
		f.logDir(f.job("/nowhere", 30*24*time.Hour, true))
	}
	f.logDir(f.job("/nowhere", time.Hour, true))
	text := f.run(0, "clean")
	if !strings.Contains(text, "remove   3 jobs") || !strings.Contains(text, "keep     1 job\n") || strings.Contains(text, "job_1") {
		t.Errorf("text = %s", text)
	}
}

func TestCleanRemovesMergedWork(t *testing.T) {
	cases := map[string]func(f *cleanFixture){
		"true merge": func(f *cleanFixture) { f.git(f.main, "merge", "-q", "--no-ff", "a", "-m", "merge") },
		"squash merge": func(f *cleanFixture) {
			f.git(f.main, "merge", "-q", "--squash", "a")
			f.git(f.main, "commit", "-qm", "squash")
			f.file(filepath.Join(f.main, "later"), "x", 0o600)
			f.git(f.main, "add", "later")
			f.git(f.main, "commit", "-qm", "later")
		},
	}
	for name, merge := range cases {
		t.Run(name, func(t *testing.T) {
			f := newCleanFixture(t)
			wt := f.worktree("a")
			for _, n := range []string{"one", "two"} {
				f.file(filepath.Join(wt, n), n, 0o600)
				f.git(wt, "add", n)
				f.git(wt, "commit", "-qm", n)
			}
			f.idle(wt)
			f.expect(f.clean(0), wt, "keep", "not merged")
			merge(f)
			f.git(f.main, "push", "-q", "origin", "main")
			f.expect(f.clean(0, "--apply"), wt, "removed", "merged into origin/main")
			if exists(t, wt) {
				t.Error("worktree still there")
			}
			f.git(f.main, "rev-parse", "--verify", "refs/heads/a")
		})
	}
}

func TestCleanRemovesAfterAnAmend(t *testing.T) {
	f := newCleanFixture(t)
	wt := f.worktree("a")
	f.file(filepath.Join(wt, "one"), "1", 0o600)
	f.git(wt, "add", "one")
	f.git(wt, "commit", "-qm", "first try")
	f.git(wt, "commit", "-q", "--amend", "-m", "second try")
	f.git(wt, "push", "-q", "origin", "HEAD:main")
	f.idle(wt)
	f.expect(f.clean(0, "--apply"), wt, "removed", "merged into origin/main")
}

func TestCleanRemovesDetachedAndSymlinkedCache(t *testing.T) {
	f := newCleanFixture(t)
	wt := f.worktree("a")
	f.git(wt, "checkout", "-q", "--detach")
	if err := os.RemoveAll(filepath.Join(wt, "node_modules")); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(f.root, "shared")
	f.file(filepath.Join(shared, "keep"), "x", 0o600)
	if err := os.Symlink(shared, filepath.Join(wt, "node_modules")); err != nil {
		t.Fatal(err)
	}
	f.idle(wt)
	f.expect(f.clean(0, "--apply"), wt, "removed", "merged")
	if !exists(t, filepath.Join(shared, "keep")) {
		t.Error("the symlink target was removed")
	}
}

func TestCleanDryRunThenApplyTwice(t *testing.T) {
	f := newCleanFixture(t)
	wt := f.worktree("a")
	f.register(wt, false)
	logs := f.logDir("job_1")
	orphan := f.logDir("job_without_row")

	doc := f.clean(0)
	f.expect(doc, wt, "remove", "merged")
	f.expect(doc, logs, "remove", "CANCELLED")
	if !exists(t, wt) || !exists(t, logs) {
		t.Fatal("dry run removed something")
	}
	if text := f.run(0, "clean"); !strings.Contains(text, "Dry run: nothing removed") || !strings.Contains(text, wt) {
		t.Errorf("text = %s", text)
	}

	doc = f.clean(0, "--apply")
	f.expect(doc, wt, "removed", "merged")
	f.expect(doc, logs, "removed", "CANCELLED")
	if exists(t, wt) || exists(t, logs) || !exists(t, orphan) {
		t.Fatalf("wt %v logs %v orphan %v", exists(t, wt), exists(t, logs), exists(t, orphan))
	}
	calls, err := os.ReadFile(filepath.Join(f.orca, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "worktree rm --worktree id:repo::"+wt+" --json") || strings.Contains(string(calls), "--force") {
		t.Errorf("calls = %s", calls)
	}

	f.file(filepath.Join(f.orca, "list.json"), `{"result":{"worktrees":[]}}`, 0o600)
	if again := f.clean(0, "--apply"); len(again.Worktrees) != 0 || len(again.Logs) != 0 {
		t.Errorf("second apply = %+v", again)
	}
}

func TestCleanOrcaUnavailable(t *testing.T) {
	f := newCleanFixture(t)
	wt := f.worktree("a")
	f.file(filepath.Join(f.orca, "down"), "", 0o600)
	doc := f.clean(0, "--apply")
	if !strings.Contains(doc.Orca, "unavailable") {
		t.Errorf("orca = %q", doc.Orca)
	}
	f.expect(doc, wt, "removed", "merged")
}

func TestCleanReclassifiesAndContinuesAfterFailure(t *testing.T) {
	f := newCleanFixture(t)
	a, b, c := f.worktree("a"), f.worktree("b"), f.worktree("c")
	for _, wt := range []string{a, b, c} {
		f.register(wt, false)
	}
	f.file(filepath.Join(f.orca, "fail"), a, 0o600)
	f.file(filepath.Join(f.orca, "hook"), "touch '"+c+"/appeared'\n", 0o600)
	doc := f.clean(1, "--apply")
	f.expect(doc, a, "failed", "rm refused")
	f.expect(doc, b, "removed", "merged")
	f.expect(doc, c, "keep", "uncommitted changes")
	if !exists(t, a) || exists(t, b) || !exists(t, c) {
		t.Errorf("a %v b %v c %v", exists(t, a), exists(t, b), exists(t, c))
	}
}

func TestCleanKeepsLogs(t *testing.T) {
	f := newCleanFixture(t)
	active := f.logDir(f.job("/nowhere", 30*24*time.Hour, false))
	recent := f.logDir(f.job("/nowhere", time.Hour, true))
	live := f.logDir(f.job("/nowhere", 30*24*time.Hour, true))
	f.file(filepath.Join(live, "attempt-1", "pgid"), strconv.Itoa(syscall.Getpgrp()), 0o600)
	doc := f.clean(0, "--apply")
	f.expect(doc, active, "keep", "job is QUEUED")
	f.expect(doc, recent, "keep", "after the cutoff")
	f.expect(doc, live, "keep", "still alive")
	for _, dir := range []string{active, recent, live} {
		if !exists(t, dir) {
			t.Errorf("%s removed", dir)
		}
	}
}

func TestCleanBadOlderThan(t *testing.T) {
	f := newCleanFixture(t)
	f.run(2, "clean", "--older-than", "soon")
}
