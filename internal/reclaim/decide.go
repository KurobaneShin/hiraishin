package reclaim

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

var cacheDirs = map[string]bool{
	".cpcache": true, ".gradle": true, ".mypy_cache": true, ".next": true, ".nuxt": true, ".output": true, ".pytest_cache": true,
	".ruff_cache": true, ".svelte-kit": true, ".tanstack": true, ".turbo": true, ".venv": true, "__pycache__": true, "dist": true,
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
	Pending    string
	Changes    []string
	Hidden     []string
	Submodule  string
	Default    string
	Merged     bool
	Orphan     string
	Nested     string
	Ignored    []string
	IgnoredTop []string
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
	case f.Pending != "":
		return false, "its git directory holds " + f.Pending + ", from an unfinished operation"
	case len(f.Changes) > 0:
		return false, "uncommitted changes: " + f.Changes[0]
	case len(f.Hidden) > 0:
		return false, "skip-worktree or assume-unchanged file: " + f.Hidden[0]
	case f.Submodule != "":
		return false, "checked-out submodule " + f.Submodule + " may hold work git cannot show from here"
	case !f.Merged:
		return false, "not merged into " + f.Default
	case f.Orphan != "":
		return false, "only this worktree reaches commit " + f.Orphan
	case f.Nested != "":
		return false, "another git repository is inside it: " + f.Nested
	}
	if reason := precious(f.Ignored, f.IgnoredTop); reason != "" {
		return false, reason
	}
	return true, "merged into " + f.Default + ", idle since " + f.HeadLog.UTC().Format(time.DateOnly)
}

func precious(ignored, top []string) string {
	for _, p := range slices.Concat(ignored, top) {
		parts := strings.Split(p, "/")
		name := parts[len(parts)-1]
		if (name == ".env" || strings.HasPrefix(name, ".env.")) && !slices.ContainsFunc(parts, func(d string) bool { return slices.Contains(dependencyDirs, d) }) {
			return "ignored environment file " + p
		}
	}
	if i := slices.IndexFunc(top, notCache); i >= 0 {
		return "ignored path that is not a known cache: " + top[i]
	}
	return ""
}

func notCache(p string) bool { return !strings.HasSuffix(p, "/") || !cacheDirs[path.Base(p)] }
