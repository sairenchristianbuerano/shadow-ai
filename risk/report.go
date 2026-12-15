package risk

import (
	"slices"

	"github.com/trustabl/shadow-ai/schema"
)

// Fill writes the result into an agent entry. It sets the score, band,
// factors, partial flag, stage, control, isolation and action, and merges the
// unchecked names into the entry's not_checked as a sorted set. It touches no
// other field and shares no memory with the result.
func (r Result) Fill(a *schema.Agent) {
	score := r.Score
	a.Score = &score
	a.Band = r.Band
	a.Factors = slices.Clone(r.Factors)
	if len(a.Factors) == 0 {
		a.Factors = nil
	}
	a.ScorePartial = r.Partial
	a.Stage = r.Stage
	a.Control = nil
	if r.Control != nil {
		c := *r.Control
		a.Control = &c
	}
	a.Isolation = nil
	if r.Isolation != nil {
		i := *r.Isolation
		a.Isolation = &i
	}
	a.Action = r.Action

	merged := append(slices.Clone(a.NotChecked), r.NotChecked...)
	slices.Sort(merged)
	merged = slices.Compact(merged)
	if len(merged) == 0 {
		merged = nil
	}
	a.NotChecked = merged
}
