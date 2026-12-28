package dispatch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/config"
)

func TestBuild(t *testing.T) {
	tests := []struct {
		name    string
		p       config.Provider
		resume  string
		want    []string
		wantEnv string
		wantRef string
		wantErr bool
	}{
		{name: "claude", p: config.Provider{Harness: config.HarnessClaudeCode, Model: "m", Effort: "high"},
			want: []string{"claude", "-p", promptArg, "--output-format", "stream-json", "--verbose", "--permission-mode", "auto", "--add-dir", "/wt", "--model", "m", "--effort", "high"}},
		{name: "glm-claude", p: config.Provider{Harness: config.HarnessGLMClaude, APIKeyEnv: "ZAI_API_KEY"},
			want:    []string{"claude", "-p", promptArg, "--output-format", "stream-json", "--verbose", "--permission-mode", "auto", "--add-dir", "/wt"},
			wantEnv: "ANTHROPIC_BASE_URL=" + GLMBaseURL, wantRef: "ANTHROPIC_AUTH_TOKEN=ZAI_API_KEY"},
		{name: "kimi", p: config.Provider{Harness: config.HarnessKimiNative},
			want: []string{"kimi", "--prompt", promptArg, "--output-format", "stream-json"}},
		{name: "opencode", p: config.Provider{Harness: config.HarnessOpenCode, HarnessAgent: "kimi-worker", Model: "p/m"},
			want: []string{"opencode", "run", "--format", "json", "--auto", "--dir", "/wt", "--agent", "kimi-worker", "--model", "p/m", promptArg}},
		{name: "agy with prefix", p: config.Provider{Harness: config.HarnessAgy, Model: "g", LaunchPrefix: []string{"flock", "~/.agy.lock"}},
			want: []string{"flock", "~/.agy.lock", "agy", "--mode", "accept-edits", "--dangerously-skip-permissions", "--add-dir", "/wt", "--output-format", "stream-json", "--model", "g", "--print", promptArg}},
		{name: "claude resume", p: config.Provider{Harness: config.HarnessClaudeCode}, resume: "d0b2f679",
			want: []string{"claude", "-p", promptArg, "--output-format", "stream-json", "--verbose", "--permission-mode", "auto", "--add-dir", "/wt", "--resume", "d0b2f679"}},
		{name: "kimi resume", p: config.Provider{Harness: config.HarnessKimiNative}, resume: "session_6149",
			want: []string{"kimi", "--prompt", promptArg, "--output-format", "stream-json", "--session", "session_6149"}},
		{name: "opencode resume", p: config.Provider{Harness: config.HarnessOpenCode}, resume: "ses_dfef",
			want: []string{"opencode", "run", "--format", "json", "--auto", "--dir", "/wt", "--session", "ses_dfef", promptArg}},
		{name: "agy resume", p: config.Provider{Harness: config.HarnessAgy}, resume: "67c2df35",
			want: []string{"agy", "--mode", "accept-edits", "--dangerously-skip-permissions", "--add-dir", "/wt", "--output-format", "stream-json", "--conversation", "67c2df35", "--print", promptArg}},
		{name: "codex", p: config.Provider{Harness: config.HarnessCodex, Model: "o3", Effort: "high"},
			want: []string{"codex", "exec", "--json", "--sandbox", "workspace-write", "--model", "o3", "-c", "model_reasoning_effort=high", promptArg}},
		{name: "codex resume", p: config.Provider{Harness: config.HarnessCodex, Model: "o3"}, resume: "0199a213-81c0-7800-8aa1-bbab2a035a53",
			want: []string{"codex", "exec", "--json", "--sandbox", "workspace-write", "--model", "o3", "resume", "0199a213-81c0-7800-8aa1-bbab2a035a53", promptArg}},
		{name: "gemini", p: config.Provider{Harness: config.HarnessGeminiCLI, Model: "gemini-2.5-pro"},
			want: []string{"gemini", "-p", promptArg, "--output-format", "stream-json", "--yolo", "--model", "gemini-2.5-pro"}},
		{name: "gemini resume", p: config.Provider{Harness: config.HarnessGeminiCLI}, resume: "a1b2c3d4-5678-90ab-cdef-1234567890ab",
			want: []string{"gemini", "-p", promptArg, "--output-format", "stream-json", "--yolo", "--resume", "a1b2c3d4-5678-90ab-cdef-1234567890ab"}},
		{name: "grok", p: config.Provider{Harness: config.HarnessGrokBuild, Model: "grok-4.7", Effort: "high"},
			want: []string{"grok", "-p", promptArg, "--output-format", "stream-json", "--always-approve", "--model", "grok-4.7", "--reasoning-effort", "high"}},
		{name: "grok resume", p: config.Provider{Harness: config.HarnessGrokBuild}, resume: "6f1e2d3c-4b5a-6978-90ab-cdef12345678",
			want: []string{"grok", "-p", promptArg, "--output-format", "stream-json", "--always-approve", "--resume", "6f1e2d3c-4b5a-6978-90ab-cdef12345678"}},
		{name: "unknown harness", p: config.Provider{Harness: "unknown"}, wantErr: true},
	}
	for _, h := range []string{config.HarnessCodex, config.HarnessGeminiCLI, config.HarnessGrokBuild} {
		if !CanResume(h) {
			t.Errorf("CanResume(%q) = false, want true", h)
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Build(tt.p, "/wt", tt.resume)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if !slices.Equal(c.Argv, tt.want) {
				t.Errorf("argv = %q\nwant   %q", c.Argv, tt.want)
			}
			join := func(kv [][2]string) string {
				var s []string
				for _, p := range kv {
					s = append(s, p[0]+"="+p[1])
				}
				return strings.Join(s, ",")
			}
			if join(c.Env) != tt.wantEnv || join(c.EnvRef) != tt.wantRef {
				t.Errorf("env = %q ref = %q", join(c.Env), join(c.EnvRef))
			}
		})
	}
}

func fakeBin(t *testing.T, name, body string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func gitRepo(t *testing.T) string {
	t.Helper()
	wt := t.TempDir()
	for _, argv := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init"}} {
		if out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", wt}, argv...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", argv, err, out)
		}
	}
	return wt
}

func prepare(t *testing.T, p config.Provider, wt, prompt string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	c, err := Build(p, wt, "")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, ScriptFile)
	if err := os.WriteFile(filepath.Join(dir, PromptFile), []byte(prompt), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte(Script(c, wt, dir)), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir, script
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestProcessAdapterRunsScript(t *testing.T) {
	fakeBin(t, "claude", `printf 'token=%s\n' "$ANTHROPIC_AUTH_TOKEN"; printf 'base=%s\n' "$ANTHROPIC_BASE_URL"; printf 'prompt=%s\n' "$2"; echo edit > file.txt; exit 3`)
	t.Setenv("ZAI_API_KEY", "sk-test-secret")
	wt := gitRepo(t)
	dir, script := prepare(t, config.Provider{Harness: config.HarnessGLMClaude, APIKeyEnv: "ZAI_API_KEY"}, wt, "it's \"quoted\" $HOME")
	if b, _ := os.ReadFile(script); strings.Contains(string(b), "sk-test-secret") {
		t.Fatal("script contains the secret value")
	}
	a, _ := NewAdapter(AdapterProcess)
	h, err := a.Spawn(context.Background(), Launch{Title: "t", Worktree: wt, Script: script})
	if err != nil || !strings.HasPrefix(h, "pid:") {
		t.Fatalf("spawn = %q %v", h, err)
	}
	var code int
	waitFor(t, "exit file", func() bool {
		var done bool
		code, done, _ = ExitCode(dir)
		return done
	})
	if code != 3 {
		t.Errorf("exit = %d", code)
	}
	log, _ := os.ReadFile(filepath.Join(dir, OutputFile))
	for _, want := range []string{"token=sk-test-secret", "base=" + GLMBaseURL, "prompt=it's \"quoted\" $HOME"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("log missing %q:\n%s", want, log)
		}
	}
	if _, err := os.Stat(filepath.Join(wt, "file.txt")); err != nil {
		t.Errorf("agent did not run in the worktree: %v", err)
	}
}

func TestClaudeConfigDirPerAccount(t *testing.T) {
	fakeBin(t, "claude", `printf '%s' "${CLAUDE_CONFIG_DIR-unset}" > .git/config-dir.txt`)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "/inherited/profile")
	for _, tt := range []struct {
		dir, want string
	}{{"~/profiles/b/home", filepath.Join(home, "profiles/b/home")}, {"/abs/acc", "/abs/acc"}, {"", "unset"}} {
		wt := gitRepo(t)
		dir, script := prepare(t, config.Provider{Harness: config.HarnessClaudeCode, ConfigDir: tt.dir}, wt, "p")
		a, _ := NewAdapter(AdapterProcess)
		if _, err := a.Spawn(context.Background(), Launch{Worktree: wt, Script: script}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "exit file", func() bool { _, done, _ := ExitCode(dir); return done })
		if got, _ := os.ReadFile(filepath.Join(wt, ".git", "config-dir.txt")); string(got) != tt.want {
			t.Errorf("config_dir %q: agent saw CLAUDE_CONFIG_DIR=%q, want %q", tt.dir, got, tt.want)
		}
	}
}

func TestStopKillsProcessGroup(t *testing.T) {
	fakeBin(t, "kimi", `trap 'echo got-int; exit 130' INT; sleep 30 & wait`)
	wt := gitRepo(t)
	dir, script := prepare(t, config.Provider{Harness: config.HarnessKimiNative}, wt, "p")
	a, _ := NewAdapter(AdapterProcess)
	if _, err := a.Spawn(context.Background(), Launch{Worktree: wt, Script: script}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "pgid", func() bool { return Alive(dir) })
	start := time.Now()
	if err := Stop(context.Background(), dir, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if Alive(dir) {
		t.Fatal("process group still alive")
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("stop took %v", time.Since(start))
	}
	if err := Stop(context.Background(), t.TempDir(), time.Second); !errors.Is(err, ErrNoProcess) {
		t.Errorf("stop without pgid = %v", err)
	}
}

func TestTmuxAdapter(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	t.Cleanup(func() { _ = exec.CommandContext(context.Background(), "tmux", "kill-server").Run() })
	fakeBin(t, "kimi", "echo from-tmux")
	wt := gitRepo(t)
	dir, script := prepare(t, config.Provider{Harness: config.HarnessKimiNative}, wt, "p")
	a, _ := NewAdapter(AdapterTmux)
	h, err := a.Spawn(context.Background(), Launch{Title: "job@kimi", Worktree: wt, Script: script})
	if err != nil || !strings.HasPrefix(h, "tmux:%") {
		t.Fatalf("spawn = %q %v", h, err)
	}
	waitFor(t, "exit file", func() bool { _, done, _ := ExitCode(dir); return done })
	if log, _ := os.ReadFile(filepath.Join(dir, OutputFile)); !strings.Contains(string(log), "from-tmux") {
		t.Errorf("log = %q", log)
	}
}

func TestOrcaAdapter(t *testing.T) {
	fixture, err := filepath.Abs(filepath.Join("testdata", "orca-worktree-list.json"))
	if err != nil {
		t.Fatal(err)
	}
	argsFile := filepath.Join(t.TempDir(), "args")
	fakeBin(t, "orca-ide", `if [ "$1 $2" = "worktree list" ]; then cat `+quote(fixture)+`; exit; fi
printf '%s\n' "$@" > `+quote(argsFile)+`
case "$4" in
path:/missing) echo '{"ok":false,"error":{"code":"selector_not_found"}}'; exit 1 ;;
esac
echo '{"ok":true,"result":{"terminal":{"handle":"term_7"}}}'`)
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	a, _ := NewAdapter(AdapterOrca)
	for _, tc := range []struct{ worktree, selector string }{
		{"/home/kurobane/Projects/akashi", `id:5027b649-01b1-4e55-9f1b-ebe3b58a713d::\\wsl.localhost\Ubuntu\home\kurobane\Projects\akashi`},
		{"/home/kurobane/Projects/hiraishin/", `id:78e25ea8-89ef-4c08-8dfa-cb94d08785ff::\\wsl.localhost\Ubuntu\home\kurobane\Projects\hiraishin`},
		{"/wt", "path:/wt"},
	} {
		h, err := a.Spawn(context.Background(), Launch{Title: "job@agy", Worktree: tc.worktree, Script: "/d/run.sh"})
		if err != nil || h != "orca:term_7" {
			t.Fatalf("spawn %s = %q %v", tc.worktree, h, err)
		}
		got, _ := os.ReadFile(argsFile)
		want := "terminal\ncreate\n--worktree\n" + tc.selector + "\n--title\njob@agy\n--command\nbash '/d/run.sh'\n--json\n"
		if string(got) != want {
			t.Errorf("args for %s = %q", tc.worktree, got)
		}
	}
	t.Setenv("WSL_DISTRO_NAME", "Debian")
	if _, err := a.Spawn(context.Background(), Launch{Title: "job@agy", Worktree: "/home/kurobane/Projects/akashi", Script: "/d/run.sh"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(argsFile); !strings.Contains(string(got), "\npath:/home/kurobane/Projects/akashi\n") {
		t.Errorf("other distro matched a UNC path: %q", got)
	}
	if _, err := a.Spawn(context.Background(), Launch{Title: "job@agy", Worktree: "/missing", Script: "/d/run.sh"}); err == nil || !strings.Contains(err.Error(), "selector_not_found") {
		t.Errorf("orca error reply lost: %v", err)
	}
	if _, err := NewAdapter("screen"); err == nil {
		t.Error("unknown adapter accepted")
	}
}

func TestOrcaAdapterUnlistedWorktree(t *testing.T) {
	main, other := gitRepo(t), gitRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.CommandContext(context.Background(), "git", "-C", main, "worktree", "add", "-q", "--detach", wt).CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v %s", err, out)
	}
	list := filepath.Join(t.TempDir(), "list.json")
	if err := os.WriteFile(list, []byte(`{"ok":true,"result":{"worktrees":[{"id":"r1::main","path":`+strconv.Quote(main)+`}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	argsFile := filepath.Join(t.TempDir(), "args")
	fakeBin(t, "orca-ide", `if [ "$1 $2" = "worktree list" ]; then cat `+quote(list)+`; exit; fi
printf '%s\n' "$@" > `+quote(argsFile)+`
case "$4" in
path:*) echo '{"ok":false,"error":{"code":"selector_not_found"}}'; exit 1 ;;
esac
echo '{"ok":true,"result":{"terminal":{"handle":"term_7"}}}'`)
	t.Setenv("WSL_DISTRO_NAME", "")
	a, _ := NewAdapter(AdapterOrca)
	if h, err := a.Spawn(context.Background(), Launch{Title: "job@agy", Worktree: wt, Script: "/d/run.sh"}); err != nil || h != "orca:term_7" {
		t.Fatalf("spawn in listed repo = %q %v", h, err)
	}
	if got, _ := os.ReadFile(argsFile); !strings.Contains(string(got), "\nid:r1::main\n") {
		t.Errorf("worktree of a listed repo not routed to its checkout: %q", got)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, ScriptFile)
	if err := os.WriteFile(script, []byte("pwd > "+quote(filepath.Join(dir, "pwd"))+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	h, err := a.Spawn(context.Background(), Launch{Title: "job@agy", Worktree: other, Script: script})
	if err != nil || !strings.HasPrefix(h, "pid:") || !strings.Contains(h, "orca fallback: path:"+other) {
		t.Fatalf("spawn outside Orca = %q %v", h, err)
	}
	waitFor(t, "pwd file", func() bool { b, _ := os.ReadFile(filepath.Join(dir, "pwd")); return len(b) > 0 })
}

func TestCheckpoint(t *testing.T) {
	wt := gitRepo(t)
	if _, err := ReadCheckpoint(context.Background(), t.TempDir()); err == nil {
		t.Error("non-git dir accepted")
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(wt, "a.go"), []byte("package a\n"), 0o644))
	must(exec.CommandContext(context.Background(), "git", "-C", wt, "add", "a.go").Run())
	must(exec.CommandContext(context.Background(), "git", "-C", wt, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "-m", "a").Run())
	must(os.WriteFile(filepath.Join(wt, "a.go"), []byte("package a\n\nvar X = 1\n"), 0o644))
	must(os.MkdirAll(filepath.Join(wt, "new"), 0o755))
	must(os.WriteFile(filepath.Join(wt, "new", "b.go"), []byte("package b\n"), 0o644))
	cp, err := ReadCheckpoint(context.Background(), wt)
	must(err)
	if cp.Branch != "main" || len(cp.Head) != 40 {
		t.Errorf("branch/head = %q %q", cp.Branch, cp.Head)
	}
	if !slices.Equal(cp.Dirty, []string{"a.go", "new/b.go"}) {
		t.Errorf("dirty = %q", cp.Dirty)
	}
	if !strings.Contains(cp.DiffStat, "a.go") {
		t.Errorf("diffstat = %q", cp.DiffStat)
	}
}

func TestResumePrompt(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "report.md")
	if err := os.WriteFile(report, []byte("- [x] step 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := PromptData{JobID: "job_1", JobName: "persist-all", Worktree: "/wt", BriefPath: "/b.md", ReportPath: report, FromProvider: "kimi", SessionID: "ses_k1", Reason: "429 You've reached your 5-hour usage limit",
		Checkpoint: Checkpoint{Head: "abc", Status: " M a.go\n?? new/b.go", DiffStat: " a.go | 2 +-"}}
	got, err := ResumePrompt(d, "")
	if err != nil {
		t.Fatal(err)
	}
	const waitRule = "Do not wait more than 5 minutes for CI, a deploy or any other external job: push, write the run ID and URL in the report, and end the job.\n"
	if !strings.HasSuffix(got, "keep the report current.\n"+waitRule) {
		t.Errorf("resume prompt lacks the external wait rule:\n%s", got)
	}
	for _, want := range []string{"resuming job persist-all (job_1)", "previous agent (kimi) stopped: 429 You've reached your 5-hour usage limit", " M a.go\n?? new/b.go", " a.go | 2 +-", "- [x] step 1", "Do not reset", "session id was ses_k1", "memory_read_session_observations (session_id ses_k1, order desc)"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q:\n%s", want, got)
		}
	}
	tmpl := filepath.Join(dir, "t.tmpl")
	if err := os.WriteFile(tmpl, []byte("{{.JobID}} from {{.FromProvider}}: {{len .Checkpoint.Status}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResumePrompt(d, tmpl); err != nil || got != "job_1 from kimi: 19" {
		t.Errorf("custom = %q %v", got, err)
	}
	cont, err := ContinuePrompt(d)
	if err != nil || !strings.Contains(cont, "quota has reset") || !strings.Contains(cont, "Continue the brief at /b.md") || !strings.HasSuffix(cont, waitRule) {
		t.Errorf("continue = %q %v", cont, err)
	}
	d.SessionID = ""
	if got, _ := ResumePrompt(d, ""); strings.Contains(got, "ai-memory") {
		t.Errorf("prompt without a session mentions ai-memory:\n%s", got)
	}
	initial, err := InitialPrompt(d)
	if err != nil || !strings.Contains(initial, "Read the brief at /b.md") || !strings.HasSuffix(initial, "open questions.\n"+waitRule) {
		t.Errorf("initial = %q %v", initial, err)
	}
	d.Enrichment = "<related-docs>\n- qmd://orca/x.md:1\n</related-docs>\n"
	if got, _ := InitialPrompt(d); !strings.Contains(got, "open questions.\n"+waitRule+"\n"+d.Enrichment) {
		t.Errorf("initial with enrichment = %q", got)
	}
	if got, _ := ResumePrompt(d, ""); !strings.Contains(got, "- [x] step 1\n\n\n"+d.Enrichment+"\nInspect the diff") {
		t.Errorf("resume with enrichment = %q", got)
	}
}
