package config

import (
	"maps"
	"strings"
)

const (
	WindowFromConfig = "config"
	WindowFromPlan   = "plan"
	WindowObserved   = "observed"
)

type Account struct {
	Plan      string
	Tier      string
	OrgID     string
	AccountID string
	Email     string
}

func (a Account) Pool() string {
	return "claude-" + short(a.OrgID) + "-" + short(a.AccountID)
}

func (a Account) ShortOrg() string { return short(a.OrgID) }

func (a Account) MaskedEmail() string {
	local, domain, ok := strings.Cut(a.Email, "@")
	if !ok || local == "" {
		return "***"
	}
	return local[:1] + "***@" + domain
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

var planWindows = map[string][]Window{
	"pro":  claudeSessionAndWeekly,
	"max":  claudeSessionAndWeekly,
	"team": claudeSessionAndWeekly,
}

var claudeSessionAndWeekly = []Window{
	{Name: "5h", Kind: "rolling", DurationHours: 5, Source: WindowFromPlan},
	{Name: "weekly", Kind: "fixed_reset", DurationHours: 168, Source: WindowFromPlan},
}

func PlanWindows(plan string) []Window {
	return append([]Window(nil), planWindows[plan]...)
}

func (c *Config) WithAccounts(accounts map[string]Account) *Config {
	out := *c
	out.Providers = maps.Clone(c.Providers)
	for id, a := range accounts {
		p, ok := out.Providers[id]
		if !ok {
			continue
		}
		p.Account = &a
		if p.SharedQuotaPool == "" {
			p.SharedQuotaPool, p.PoolFromAccount = a.Pool(), true
		}
		if len(p.Windows) == 0 {
			p.Windows = PlanWindows(a.Plan)
		}
		out.Providers[id] = p
	}
	return &out
}
