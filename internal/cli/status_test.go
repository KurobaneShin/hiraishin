package cli

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/ledger"
)

func TestStatusJSONListsActiveJobs(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	jobs := []ledger.JobRow{
		{ID: "job_1", Name: "fix-auth", State: ledger.JobRunningState, CurrentProvider: "claude", WorktreePath: "/wt/auth", TerminalHandle: "orca:term_abc", FailoverCount: 1, CreatedAt: now.Add(-90 * time.Minute), UpdatedAt: now.Add(-10 * time.Minute)},
		{ID: "job_2", Name: "docs-sweep", State: ledger.JobWaitingQuotaState, Backlog: true, WorktreePath: "/wt/docs", CreatedAt: now.Add(-5 * time.Minute), UpdatedAt: now.Add(-5 * time.Minute)},
	}
	doc := buildStatus(nil, nil, nil, 85, "balanced", jobs, now)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	validate(t, "status.schema.json", string(raw))
	var parsed struct {
		JobList []map[string]any `json:"job_list"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.JobList) != 2 {
		t.Fatalf("job_list = %v, want 2 jobs", parsed.JobList)
	}
	first, second := parsed.JobList[0], parsed.JobList[1]
	want := map[string]any{"id": "job_1", "name": "fix-auth", "state": "RUNNING", "provider": "claude", "worktree": "/wt/auth", "terminal_handle": "orca:term_abc", "failover_count": float64(1), "backlog": false, "created_at": "2026-11-25T10:30:00Z", "updated_at": "2026-11-25T11:50:00Z"}
	for k, v := range want {
		if first[k] != v {
			t.Errorf("job_1 %s = %v, want %v", k, first[k], v)
		}
	}
	if _, ok := second["provider"]; ok || second["backlog"] != true || second["terminal_handle"] != nil {
		t.Errorf("job_2 = %v, want no provider, no terminal handle, backlog true", second)
	}
}

func TestStatusJSONHasEmptyJobListWithNoJobs(t *testing.T) {
	raw, err := json.Marshal(buildStatus(nil, nil, nil, 85, "balanced", nil, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	validate(t, "status.schema.json", string(raw))
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if list, ok := parsed["job_list"].([]any); !ok || len(list) != 0 {
		t.Fatalf("job_list = %#v, want []", parsed["job_list"])
	}
}
