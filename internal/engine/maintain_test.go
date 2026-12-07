package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/config"
	"github.com/KurobaneShin/hiraishin/internal/ledger"
)

func TestExpiredWindowsAdvanceWithoutANewSample(t *testing.T) {
	ctx := context.Background()
	stale := time.Date(2026, 12, 3, 7, 20, 0, 0, time.UTC)
	now := stale.Add(-time.Hour)
	e := openClaudeEngine(t, &now)
	e.UseAccounts(func(*config.Config) map[string]config.Account {
		return map[string]config.Account{"claude": {Plan: "max", OrgID: "org", AccountID: "acct"}}
	})
	used82, used94 := 82.0, 94.0
	weeklyReset := time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC)
	if err := e.Ledger.Append(ctx,
		ledger.Event{ProviderID: "claude", Source: ledger.SourceSensor, Payload: ledger.QuotaSampled{WindowName: "5h", WindowKind: "rolling", UsedPct: &used82, ResetsAt: stale, Confidence: ledger.ConfidenceExact}},
		ledger.Event{ProviderID: "claude", Source: ledger.SourceSensor, Payload: ledger.QuotaSampled{WindowName: "weekly", WindowKind: "fixed_reset", UsedPct: &used94, ResetsAt: weeklyReset.Add(7 * 24 * time.Hour), Confidence: ledger.ConfidenceExact}},
	); err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC)
	if err := e.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	wins, err := e.Ledger.Reader().Windows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ledger.WindowRow{}
	for _, w := range wins {
		got[w.Name] = w
	}
	if w := got["5h"]; w.UsedPct == nil || *w.UsedPct != 0 || !w.ResetsAt.IsZero() {
		t.Errorf("expired 5h = used %v resets %v, want 0%% and no reset until the next use", deref(w.UsedPct), w.ResetsAt)
	}
	if w := got["weekly"]; w.UsedPct == nil || *w.UsedPct != 0 || !w.ResetsAt.Equal(weeklyReset.Add(3*7*24*time.Hour)) {
		t.Errorf("expired weekly = used %v resets %v, want 0%% and the next weekly boundary %v", deref(w.UsedPct), w.ResetsAt, weeklyReset.Add(3*7*24*time.Hour))
	}
	seq, _ := e.Ledger.Reader().LastSeq(ctx)
	if err := e.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	if again, _ := e.Ledger.Reader().LastSeq(ctx); again != seq {
		t.Errorf("a second Maintain appended %d events, want none", again-seq)
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
