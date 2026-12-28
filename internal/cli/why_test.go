package cli

import (
	"strings"
	"testing"

	"github.com/KurobaneShin/hiraishin/internal/scheduler"
)

func TestWhyShowsNearLimitHeadroomInsteadOfAPenalty(t *testing.T) {
	render := func(c scheduler.Candidate) string {
		c.Provider, c.Status = "claude", scheduler.StatusSelected
		c.Features, c.Weighted = &scheduler.Features{Expiry: 0.88}, &scheduler.Features{Expiry: 0.44}
		var b strings.Builder
		renderWhy(&b, whyJob{ID: "job_1"}, scheduler.Decision{Candidates: []scheduler.Candidate{c}}, palette{})
		return b.String()
	}
	if got := render(scheduler.Candidate{NearLimitHeadroom: true}); !strings.Contains(got, "near limit (headroom ok)") {
		t.Errorf("why hides the headroom:\n%s", got)
	}
	got := render(scheduler.Candidate{DegradedPenalty: scheduler.DegradedPenalty})
	if !strings.Contains(got, "near limit -0.080") || strings.Contains(got, "headroom ok") {
		t.Errorf("why hides the penalty:\n%s", got)
	}
}
