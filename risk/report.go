package risk

import (
	"slices"

	"github.com/trustabl/shadow-ai/schema"
)

// Fill writes the result into an agent entry. It sets the score, band,
// factors, partial flag, stage, control, isolation and action. In the entry's
// not_checked it replaces the names this package writes and keeps the others,
// then merges the result's names in as a sorted set. It touches no other field
// and shares no memory with the result.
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

	owned := []string{FactorPrivileged, FactorSensitiveReach, FactorActiveRisk, NotCheckedStage, NotCheckedServerPolicy}
	merged := slices.DeleteFunc(slices.Clone(a.NotChecked), func(n string) bool {
		return slices.Contains(owned, n)
	})
	merged = append(merged, r.NotChecked...)
	slices.Sort(merged)
	merged = slices.Compact(merged)
	if len(merged) == 0 {
		merged = nil
	}
	a.NotChecked = merged
}
