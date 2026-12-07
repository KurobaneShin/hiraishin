package config

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func claudeProviders(ids ...string) *Config {
	c := &Config{Providers: map[string]Provider{}}
	for _, id := range ids {
		c.Providers[id] = Provider{Harness: HarnessClaudeCode}
	}
	return c
}

var (
	maxAccount  = Account{Plan: "max", Tier: "default_claude_max_20x", OrgID: "11111111-aaaa-4aaa-8aaa-000000000001", AccountID: "22222222-bbbb-4bbb-8bbb-000000000001"}
	teamAccount = Account{Plan: "team", Tier: "default_claude_max_5x", OrgID: "33333333-cccc-4ccc-8ccc-000000000001", AccountID: "22222222-bbbb-4bbb-8bbb-000000000001"}
)

func windowSummary(ws []Window) []string {
	var out []string
	for _, w := range ws {
		out = append(out, fmt.Sprintf("%s/%s/%g/%s", w.Name, w.Kind, w.DurationHours, w.Source))
	}
	return out
}

func TestTwoProvidersOnTheSameAccountShareOnePool(t *testing.T) {
	c := claudeProviders("claude", "claude-b").WithAccounts(map[string]Account{"claude": maxAccount, "claude-b": maxAccount})
	if got := c.PoolMembers("claude"); !slices.Equal(got, []string{"claude", "claude-b"}) {
		t.Fatalf("pool members = %v, want both providers", got)
	}
	if !c.Providers["claude"].PoolFromAccount {
		t.Error("pool should be marked as derived from the account")
	}
}

func TestProvidersOnDifferentAccountsGetDifferentPools(t *testing.T) {
	c := claudeProviders("claude", "claude-b").WithAccounts(map[string]Account{"claude": teamAccount, "claude-b": maxAccount})
	if a, b := c.Providers["claude"].SharedQuotaPool, c.Providers["claude-b"].SharedQuotaPool; a == b || a == "" {
		t.Fatalf("pools = %q and %q, want two different pools (same user, different orgs)", a, b)
	}
}

func TestPlanTableGivesTheWindowsWhenTheConfigListsNone(t *testing.T) {
	want := []string{"5h/rolling/5/plan", "weekly/fixed_reset/168/plan"}
	for _, plan := range []string{"pro", "max", "team"} {
		a := maxAccount
		a.Plan = plan
		c := claudeProviders("claude").WithAccounts(map[string]Account{"claude": a})
		if got := windowSummary(c.Providers["claude"].Windows); !slices.Equal(got, want) {
			t.Errorf("plan %s windows = %v, want %v", plan, got, want)
		}
	}
	a := maxAccount
	a.Plan = "enterprise"
	if got := claudeProviders("claude").WithAccounts(map[string]Account{"claude": a}).Providers["claude"].Windows; len(got) != 0 {
		t.Errorf("plan without a table entry got windows %v, want none (observed windows only)", windowSummary(got))
	}
}

func TestConfigPoolAndWindowsOverrideTheAccount(t *testing.T) {
	c := claudeProviders("claude")
	c.Providers["claude"] = Provider{Harness: HarnessClaudeCode, SharedQuotaPool: "mine", Windows: []Window{{Name: "weekly", Kind: "fixed_reset", DurationHours: 168}}}
	got := c.WithAccounts(map[string]Account{"claude": teamAccount}).Providers["claude"]
	if got.SharedQuotaPool != "mine" || got.PoolFromAccount {
		t.Errorf("pool = %q (derived %v), want the configured one", got.SharedQuotaPool, got.PoolFromAccount)
	}
	if w := windowSummary(got.Windows); !slices.Equal(w, []string{"weekly/fixed_reset/168/"}) {
		t.Errorf("windows = %v, want the configured weekly window only", w)
	}
	if got.Account == nil || got.Account.Plan != "team" {
		t.Errorf("account = %+v, want the team account attached for display", got.Account)
	}
}

func TestWithAccountsLeavesTheLoadedConfigUntouched(t *testing.T) {
	base := claudeProviders("claude")
	first := base.WithAccounts(map[string]Account{"claude": maxAccount})
	second := base.WithAccounts(map[string]Account{"claude": teamAccount})
	if base.Providers["claude"].SharedQuotaPool != "" || base.Providers["claude"].Windows != nil {
		t.Fatalf("base config changed: %+v", base.Providers["claude"])
	}
	if first.Providers["claude"].SharedQuotaPool == second.Providers["claude"].SharedQuotaPool {
		t.Error("a new login must move the provider to the new account's pool")
	}
	if none := base.WithAccounts(nil).Providers["claude"]; none.SharedQuotaPool != "" || none.Account != nil {
		t.Errorf("no account: provider = %+v, want unchanged", none)
	}
}

func TestPoolsFollowAccountIdentityProperty(t *testing.T) {
	accounts := []Account{maxAccount, teamAccount, {Plan: "pro", OrgID: "44444444-dddd-4ddd-8ddd-000000000001", AccountID: "55555555-eeee-4eee-8eee-000000000001"}}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		n := 1 + r.IntN(6)
		ids := make([]string, n)
		assigned := map[string]Account{}
		for i := range ids {
			ids[i] = fmt.Sprintf("p%d", i)
			assigned[ids[i]] = accounts[r.IntN(len(accounts))]
		}
		c := claudeProviders(ids...).WithAccounts(assigned)
		for _, a := range ids {
			for _, b := range ids {
				same := slices.Contains(c.PoolMembers(a), b)
				want := assigned[a].OrgID == assigned[b].OrgID && assigned[a].AccountID == assigned[b].AccountID
				if same != want {
					t.Fatalf("%s and %s share a pool = %v, want %v (accounts %+v / %+v)", a, b, same, want, assigned[a], assigned[b])
				}
			}
		}
	}
}

func TestMaskedEmailAndShortOrg(t *testing.T) {
	a := Account{Email: "someone@example.com", OrgID: "33333333-cccc-4ccc-8ccc-000000000001"}
	if got := a.MaskedEmail(); got != "s***@example.com" {
		t.Errorf("masked email = %q", got)
	}
	if got := a.ShortOrg(); got != "33333333" {
		t.Errorf("short org = %q", got)
	}
	if got := (Account{Email: "x"}).MaskedEmail(); got != "***" {
		t.Errorf("masked malformed email = %q", got)
	}
}
