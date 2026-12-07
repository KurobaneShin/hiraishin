package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/config"
	"github.com/KurobaneShin/hiraishin/internal/engine"
)

const claudeConfig = `
schema_version = 1
[providers.claude]
harness = "claude-code"
quality_tier = 5
scarcity_tier = 4
speed_tier = 3
[providers.claude-b]
harness = "claude-code"
config_dir = "~/profiles/b"
quality_tier = 5
scarcity_tier = 4
speed_tier = 3
[roles.default]
allowed_providers = ["claude", "claude-b"]
min_quality_tier = 3
`

func openClaudeEngine(t *testing.T, now *time.Time) *engine.Engine {
	t.Helper()
	dir := t.TempDir()
	paths := config.Paths{Config: filepath.Join(dir, "p.toml"), DataDir: filepath.Join(dir, "data")}
	if err := os.WriteFile(paths.Config, []byte(claudeConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := engine.Open(context.Background(), paths, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func TestAccountsDrivePoolsAndFollowANewLogin(t *testing.T) {
	now := time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)
	e := openClaudeEngine(t, &now)
	same := config.Account{Plan: "max", OrgID: "org-max", AccountID: "acct"}
	accounts := map[string]config.Account{"claude": same, "claude-b": same}
	e.UseAccounts(func(*config.Config) map[string]config.Account { return accounts })
	if got := e.Cfg.PoolMembers("claude"); !slices.Equal(got, []string{"claude", "claude-b"}) {
		t.Fatalf("same account: pool members = %v, want both", got)
	}
	if e.RefreshAccounts() {
		t.Error("unchanged accounts must not count as a change")
	}
	accounts = map[string]config.Account{"claude": {Plan: "team", OrgID: "org-team", AccountID: "acct"}, "claude-b": same}
	if !e.RefreshAccounts() {
		t.Fatal("a new login must count as a change")
	}
	if got := e.Cfg.PoolMembers("claude"); !slices.Equal(got, []string{"claude"}) {
		t.Fatalf("after the new login: pool members = %v, want claude alone", got)
	}
	if p := e.Cfg.Providers["claude"]; p.Account == nil || p.Account.Plan != "team" || len(p.Windows) != 2 {
		t.Fatalf("claude = %+v, want the team account and its plan windows", p)
	}
}
