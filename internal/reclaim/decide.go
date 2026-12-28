package reclaim

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

var cacheDirs = map[string]bool{
	".cpcache": true, ".gradle": true, ".mypy_cache": true, ".next": true, ".nuxt": true, ".pytest_cache": true,
	".ruff_cache": true, ".svelte-kit": true, ".turbo": true, ".venv": true, "__pycache__": true, "dist": true,
	"graphify-out": true, "node_modules": true, "target": true,
}

var dependencyDirs = []string{".venv", "node_modules"}

type facts struct {
	ActiveJob  string
	Locked     bool
	Pinned     bool
	PID        int
	GitError   string
	HeadLog    time.Time
	JobUpdated time.Time
	Changes    []string
	Hidden     []string
	Submodule  string
	Default    string
	Merged     bool
	Orphan     string
	Ignored    []string
}

func inUse(f facts, cutoff time.Time) string {
	switch {
	case f.ActiveJob != "":
		return "job " + f.ActiveJob + " is still active in it"
	case f.Locked:
		return "locked by git worktree lock"
	case f.Pinned:
		return "pinned in Orca"
	case f.PID != 0:
		return fmt.Sprintf("process %d is running inside it", f.PID)
	case !f.HeadLog.Before(cutoff):
		return "HEAD moved " + f.HeadLog.UTC().Format(time.DateOnly) + ", after the cutoff"
	case !f.JobUpdated.Before(cutoff):
		return "a job used it " + f.JobUpdated.UTC().Format(time.DateOnly) + ", after the cutoff"
	}
	return ""
}

func decide(f facts, cutoff time.Time) (bool, string) {
	if reason := inUse(f, cutoff); reason != "" {
		return false, reason
	}
	switch {
	case f.GitError != "":
		return false, "git: " + f.GitError
	case len(f.Changes) > 0:
		return false, "uncommitted changes: " + f.Changes[0]
	case len(f.Hidden) > 0:
		return false, "skip-worktree or assume-unchanged file: " + f.Hidden[0]
	case f.Submodule != "":
		return false, "checked-out submodule " + f.Submodule + " may hold work git cannot show from here"
	case !f.Merged:
		return false, "not merged into " + f.Default
	case f.Orphan != "":
		return false, "detached HEAD reflog holds unreachable commit " + f.Orphan
	}
	if reason := precious(f.Ignored); reason != "" {
		return false, reason
	}
	return true, "merged into " + f.Default + ", idle since " + f.HeadLog.UTC().Format(time.DateOnly)
}

func precious(ignored []string) string {
	other := ""
	for _, p := range ignored {
		parts := strings.Split(p, "/")
		dirs := parts[:len(parts)-1]
		name := path.Base(p)
		if (name == ".env" || strings.HasPrefix(name, ".env.")) && !slices.ContainsFunc(dirs, func(d string) bool { return slices.Contains(dependencyDirs, d) }) {
			return "ignored environment file " + p
		}
		if other == "" && !slices.ContainsFunc(dirs, func(d string) bool { return cacheDirs[d] }) {
			other = "ignored path that is not a known cache: " + p
		}
	}
	return other
}
