package dispatch

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	AdapterProcess = "process"
	AdapterTmux    = "tmux"
	AdapterOrca    = "orca"
	tmuxSession    = "hiraishin"
	orcaBinary     = "orca-ide"
)

type Launch struct {
	Title    string
	Worktree string
	Script   string
}

type Adapter interface {
	Spawn(ctx context.Context, l Launch) (string, error)
}

func NewAdapter(name string) (Adapter, error) {
	switch name {
	case AdapterProcess, "":
		return process{}, nil
	case AdapterTmux:
		return tmux{}, nil
	case AdapterOrca:
		return orca{}, nil
	default:
		return nil, fmt.Errorf("unknown terminal adapter %q", name)
	}
}

type process struct{}

func (process) Spawn(_ context.Context, l Launch) (string, error) {
	cmd := exec.Command("bash", l.Script) //nolint:noctx
	cmd.Dir = l.Worktree
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start %s: %w", l.Script, err)
	}
	go func() { _ = cmd.Wait() }()
	return "pid:" + strconv.Itoa(cmd.Process.Pid), nil
}

func output(ctx context.Context, name string, argv ...string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, argv...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(argv, " "), err, cmp.Or(strings.TrimSpace(stderr.String()), strings.TrimSpace(string(out))))
	}
	return strings.TrimRight(string(out), " \t\r\n"), nil
}

type tmux struct{}

func (tmux) Spawn(ctx context.Context, l Launch) (string, error) {
	if _, err := output(ctx, "tmux", "has-session", "-t", tmuxSession); err != nil {
		if _, err := output(ctx, "tmux", "new-session", "-d", "-s", tmuxSession); err != nil {
			return "", err
		}
	}
	pane, err := output(ctx, "tmux", "new-window", "-d", "-P", "-F", "#{pane_id}", "-t", tmuxSession+":", "-n", l.Title, "-c", l.Worktree, "bash "+quote(l.Script))
	if err != nil {
		return "", err
	}
	return "tmux:" + pane, nil
}

type orca struct{}

type OrcaWorktree struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	HostID   string `json:"hostId"`
	IsPinned bool   `json:"isPinned"`
}

type OrcaList struct {
	Worktrees []OrcaWorktree `json:"worktrees"`
	Truncated bool           `json:"truncated"`
}

func ListOrcaWorktrees(ctx context.Context, flags ...string) (OrcaList, error) {
	out, err := output(ctx, orcaBinary, append([]string{"worktree", "list", "--json"}, flags...)...)
	if err != nil {
		return OrcaList{}, err
	}
	var doc struct {
		Result OrcaList `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return OrcaList{}, fmt.Errorf("orca worktree list: %w", err)
	}
	distro := os.Getenv("WSL_DISTRO_NAME")
	for i, w := range doc.Result.Worktrees {
		doc.Result.Worktrees[i].Path = wslPath(w.Path, distro)
	}
	return doc.Result, nil
}

func RemoveOrcaWorktree(ctx context.Context, id string) error {
	_, err := output(ctx, orcaBinary, "worktree", "rm", "--worktree", "id:"+id, "--json")
	return err
}

func orcaSelector(ctx context.Context, worktree string) (string, error) {
	list, err := ListOrcaWorktrees(ctx)
	if err != nil {
		return "", err
	}
	want := filepath.Clean(worktree)
	main, repo := mainCheckout(ctx, want), ""
	for _, w := range list.Worktrees {
		if w.ID == "" {
			continue
		}
		switch w.Path {
		case want:
			return "id:" + w.ID, nil
		case main:
			repo = cmp.Or(repo, "id:"+w.ID)
		}
	}
	return cmp.Or(repo, "path:"+worktree), nil
}

func mainCheckout(ctx context.Context, worktree string) string {
	common, err := git(ctx, worktree, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || filepath.Base(common) != ".git" {
		return ""
	}
	return filepath.Dir(common)
}

func wslPath(p, distro string) string {
	if distro != "" {
		for _, host := range []string{`\\wsl.localhost\`, `\\wsl$\`} {
			prefix := host + distro + `\`
			if len(p) >= len(prefix) && strings.EqualFold(p[:len(prefix)], prefix) {
				return filepath.Clean("/" + strings.ReplaceAll(p[len(prefix):], `\`, "/"))
			}
		}
	}
	return filepath.Clean(p)
}

func (orca) Spawn(ctx context.Context, l Launch) (string, error) {
	selector, err := orcaSelector(ctx, l.Worktree)
	if err != nil {
		return "", err
	}
	out, err := output(ctx, orcaBinary, "terminal", "create", "--worktree", selector, "--title", l.Title, "--command", "bash "+quote(l.Script), "--json")
	if err != nil && strings.Contains(err.Error(), "selector_not_found") {
		h, perr := process{}.Spawn(ctx, l)
		if perr != nil {
			return "", errors.Join(err, perr)
		}
		return h + " (orca fallback: " + selector + " not in Orca)", nil
	}
	if err != nil {
		return "", err
	}
	var doc any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return "", fmt.Errorf("orca terminal create: %w", err)
	}
	if h := findHandle(doc); h != "" {
		return "orca:" + h, nil
	}
	return "", errors.New("orca terminal create: no terminal handle in reply")
}

func findHandle(v any) string {
	switch t := v.(type) {
	case map[string]any:
		if h, ok := t["handle"].(string); ok && h != "" {
			return h
		}
		for _, x := range t {
			if h := findHandle(x); h != "" {
				return h
			}
		}
	case []any:
		for _, x := range t {
			if h := findHandle(x); h != "" {
				return h
			}
		}
	}
	return ""
}
