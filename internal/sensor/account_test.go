package sensor

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/config"
)

func credentials(plan, org, account string) string {
	return `{"claudeAiOauth":{"accessToken":"tok-secret","refreshToken":"ref-secret","expiresAt":1895400000000,"subscriptionType":"` + plan + `","rateLimitTier":"default_claude_max_20x","organizationUuid":"` + org + `","accountUuid":"` + account + `"}}`
}

func TestAccountReaderReadsPlanAndIdentityWithoutSecrets(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", ".credentials.json"), credentials("team", "org-aaaa-1111", "acct-bbbb-2222"))
	writeFile(t, filepath.Join(home, ".claude.json"), `{"projects":{},"oauthAccount":{"accountUuid":"acct-bbbb-2222","organizationUuid":"org-aaaa-1111","emailAddress":"dev@example.com"}}`)
	writeFile(t, filepath.Join(home, "profiles", "b", ".credentials.json"), credentials("max", "org-cccc-3333", "acct-bbbb-2222"))
	writeFile(t, filepath.Join(home, "profiles", "b", ".claude.json"), `{"oauthAccount":{"accountUuid":"acct-bbbb-2222","emailAddress":"dev@example.com"}}`)
	writeFile(t, filepath.Join(home, "profiles", "nologin", ".claude.json"), `{}`)
	cfg := &config.Config{Providers: map[string]config.Provider{
		"claude":   {Harness: config.HarnessClaudeCode},
		"claude-b": {Harness: config.HarnessClaudeCode, ConfigDir: "~/profiles/b"},
		"none":     {Harness: config.HarnessClaudeCode, ConfigDir: "~/profiles/nologin"},
		"kimi":     {Harness: config.HarnessKimiNative},
	}}
	got := NewAccountReader(home).Read(cfg)
	want := map[string]config.Account{
		"claude":   {Plan: "team", Tier: "default_claude_max_20x", OrgID: "org-aaaa-1111", AccountID: "acct-bbbb-2222", Email: "dev@example.com"},
		"claude-b": {Plan: "max", Tier: "default_claude_max_20x", OrgID: "org-cccc-3333", AccountID: "acct-bbbb-2222", Email: "dev@example.com"},
	}
	if len(got) != len(want) || got["claude"] != want["claude"] || got["claude-b"] != want["claude-b"] {
		t.Fatalf("accounts = %+v\nwant %+v", got, want)
	}
	for _, a := range got {
		if s := strings.Join([]string{a.Plan, a.Tier, a.OrgID, a.AccountID, a.Email}, " "); strings.Contains(s, "secret") {
			t.Fatalf("account carries a credential: %q", s)
		}
	}
}

func TestAccountReaderSkipsAnEmailFromAnotherAccount(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", ".credentials.json"), credentials("pro", "org-new", "acct-new"))
	writeFile(t, filepath.Join(home, ".claude.json"), `{"oauthAccount":{"accountUuid":"acct-old","emailAddress":"old@example.com"}}`)
	cfg := &config.Config{Providers: map[string]config.Provider{"claude": {Harness: config.HarnessClaudeCode}}}
	if got := NewAccountReader(home).Read(cfg)["claude"]; got.Email != "" || got.Plan != "pro" {
		t.Fatalf("account = %+v, want plan pro and no stale email", got)
	}
}

func TestClaudeSensorReportsThePlanWindows(t *testing.T) {
	cases := []struct {
		plan, fixture string
		want          []string
	}{
		{"team", "claude_oauth_usage_team.json", []string{"5h 17%", "weekly 48%"}},
		{"max", "claude_oauth_usage_max_idle.json", []string{"5h 0%", "weekly 94%"}},
		{"pro", "claude_oauth_usage.json", []string{"5h 51%", "weekly 41%"}},
		{"enterprise", "claude_oauth_usage_no_5h.json", []string{"weekly 86%"}},
	}
	for _, c := range cases {
		t.Run(c.plan, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(fixture(t, "endpoint/"+c.fixture))
			}))
			defer srv.Close()
			home := t.TempDir()
			writeFile(t, filepath.Join(home, ".claude", ".credentials.json"), credentials(c.plan, "org-1", "acct-1"))
			cfg := &config.Config{Providers: map[string]config.Provider{"claude": {Harness: config.HarnessClaudeCode, Sensor: config.Sensor{Mode: "auto"}}}}
			cfg = cfg.WithAccounts(NewAccountReader(home).Read(cfg))
			p := &Probe{Client: srv.Client(), Home: home, Now: func() time.Time { return time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC) }, URLs: map[Family]string{FamilyClaude: srv.URL}}
			s, err := p.Sample(context.Background(), cfg.Providers["claude"])
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, x := range s {
				got = append(got, fmt.Sprintf("%s %g%%", x.Window, *x.UsedPct))
			}
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("samples = %v, want %v", got, c.want)
			}
		})
	}
}
