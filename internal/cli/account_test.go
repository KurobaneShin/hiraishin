package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const claudeAccountsConfig = `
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
[[providers.claude-b.windows]]
name = "weekly"
kind = "fixed_reset"
duration_hours = 168
[roles.default]
allowed_providers = ["claude", "claude-b"]
min_quality_tier = 3
`

func login(t *testing.T, dir, plan, org string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	creds := `{"claudeAiOauth":{"accessToken":"tok-secret","expiresAt":1,"subscriptionType":"` + plan + `","rateLimitTier":"tier-` + plan + `","organizationUuid":"` + org + `","accountUuid":"acct-0000-1111"}}`
	profile := `{"oauthAccount":{"accountUuid":"acct-0000-1111","emailAddress":"dev@example.com"}}`
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStatusShowsEachClaudeAccountPlanAndWindowSource(t *testing.T) {
	h := newHarness(t)
	home := h.env.Getenv("HOME")
	if err := os.WriteFile(h.env.Getenv("HIRAISHIN_CONFIG"), []byte(claudeAccountsConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	login(t, filepath.Join(home, ".claude"), "team", "team0000-org")
	login(t, filepath.Join(home, "profiles", "b"), "max", "max00000-org")
	if err := os.Rename(filepath.Join(home, ".claude", ".claude.json"), filepath.Join(home, ".claude.json")); err != nil {
		t.Fatal(err)
	}
	doc := h.run(0, "status", "--json", "--no-sensors")
	validate(t, "status.schema.json", doc)
	if strings.Contains(doc, "secret") || strings.Contains(doc, "dev@example.com") {
		t.Fatalf("status leaked a token or a full email:\n%s", doc)
	}
	var parsed statusDoc
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatal(err)
	}
	got := map[string]statusProvider{}
	for _, p := range parsed.Providers {
		got[p.ID] = p
	}
	a, b := got["claude"], got["claude-b"]
	if a.Account == nil || a.Account.Plan != "team" || a.Account.Email != "d***@example.com" || a.Account.Org != "team0000" || a.Account.PoolSource != "account" {
		t.Errorf("claude account = %+v", a.Account)
	}
	if b.Account == nil || b.Account.Plan != "max" {
		t.Errorf("claude-b account = %+v", b.Account)
	}
	if a.Pool == b.Pool || a.Pool == "" {
		t.Errorf("pools = %q and %q, want two pools for two accounts", a.Pool, b.Pool)
	}
	if len(a.Windows) != 2 || a.Windows[0].Source != "plan" || len(b.Windows) != 1 || b.Windows[0].Source != "config" {
		t.Errorf("windows = %+v / %+v, want team 5h+weekly from the plan and the configured weekly for claude-b", a.Windows, b.Windows)
	}
	text := h.run(0, "status", "--no-sensors")
	for _, want := range []string{"team · d***@example.com · org team0000", "max · d***@example.com · org max00000", "plan", "config"} {
		if !strings.Contains(text, want) {
			t.Errorf("status text lacks %q:\n%s", want, text)
		}
	}

	login(t, filepath.Join(home, "profiles", "b"), "team", "team0000-org")
	doc = h.run(0, "status", "--json", "--no-sensors")
	parsed = statusDoc{}
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatal(err)
	}
	pools := map[string]string{}
	for _, p := range parsed.Providers {
		pools[p.ID] = p.Pool
	}
	if pools["claude"] != pools["claude-b"] {
		t.Errorf("same account: pools = %v, want one pool", pools)
	}
}
