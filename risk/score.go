package risk

import (
	"slices"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// Factor names, in the order they are written.
const (
	FactorNoOwner        = "no_owner"
	FactorNoContract     = "no_contract"
	FactorPrivileged     = "privileged_access"
	FactorSensitiveReach = "sensitive_reach"
	FactorTimeUngoverned = "time_ungoverned"
	FactorActiveRisk     = "active_risk"
	FactorCapped         = "capped"
	FactorConfidence     = "detection_confidence"
	FactorRetired        = "retired"
)

// Bands of a score.
const (
	BandLow    = "low"
	BandMedium = "medium"
	BandHigh   = "high"
)

// Band gives the band of a score: high from 70, medium from 40, else low.
func Band(score int) string {
	switch {
	case score >= 70:
		return BandHigh
	case score >= 40:
		return BandMedium
	}
	return BandLow
}

// scored is the outcome of scoring one agent.
type scored struct {
	score     int
	factors   []schema.Factor
	unchecked []string
	partial   bool
}

// scoreOf scores the facts. strength is the control strength, 0 to 4. The age
// factor is left out when withAge is false.
func scoreOf(f Facts, strength int, now time.Time, withAge bool) scored {
	if f.Retired {
		return scored{factors: []schema.Factor{{Factor: FactorRetired}}}
	}

	var factors []schema.Factor
	var unchecked []string
	raw, room := 0, 0
	add := func(name string, points int) {
		if points != 0 {
			factors = append(factors, schema.Factor{Factor: name, Points: points})
			raw += points
		}
	}

	add(FactorNoOwner, ownerPoints(f.Owner))
	add(FactorNoContract, contractPoints(f.TrustablContract, strength))
	for _, d := range []struct {
		name  string
		state Check
	}{{FactorPrivileged, f.Privileged}, {FactorSensitiveReach, f.SensitiveReach}} {
		switch d.state {
		case Found:
			add(d.name, 20)
		case NoneFound:
		default:
			unchecked = append(unchecked, d.name)
			room += 20
		}
	}
	if withAge && strength < 3 {
		add(FactorTimeUngoverned, agePoints(f, now))
	}
	active := activePoints(f.Risks)
	add(FactorActiveRisk, active)
	if active < 20 && !allChecked(f.SignalsChecked) {
		unchecked = append(unchecked, FactorActiveRisk)
		room += 20 - active
	}

	score, over, cut := finish(raw, f.Confidence)
	if over > 0 {
		factors = append(factors, schema.Factor{Factor: FactorCapped, Points: -over})
	}
	if cut > 0 {
		factors = append(factors, schema.Factor{Factor: FactorConfidence, Points: -cut})
	}
	ceiling, _, _ := finish(raw+room, f.Confidence)
	return scored{score: score, factors: factors, unchecked: unchecked, partial: ceiling > score}
}

// finish caps the raw points at 100, then cuts them by the confidence. It
// returns the score, the points cut by the cap and the points cut by the
// confidence.
func finish(raw, confidence int) (score, over, cut int) {
	if raw > 100 {
		over = raw - 100
	}
	s := raw - over
	c := min(max(confidence, 0), 100)
	if c < 100 && s > 0 {
		cut = s * (100 - c) / 100
	}
	return s - cut, over, cut
}

func ownerPoints(o OwnerTier) int {
	switch o {
	case OwnerWeak:
		return 10
	case OwnerStrong:
		return 5
	case OwnerConfirmed:
		return 0
	}
	return 20
}

func contractPoints(contract bool, strength int) int {
	switch {
	case contract || strength >= 3:
		return 0
	case strength >= 1:
		return 10
	}
	return 20
}

// agePoints scores the time the agent has gone ungoverned. A time after now
// counts as no time, and an unknown start counts as the longest.
func agePoints(f Facts, now time.Time) int {
	since := f.FirstSeen
	if f.LastGoverned.After(since) {
		since = f.LastGoverned
	}
	if since.IsZero() {
		return 20
	}
	age := max(now.Sub(since), 0)
	switch {
	case age >= 30*24*time.Hour:
		return 20
	case age >= 7*24*time.Hour:
		return 15
	case age >= 24*time.Hour:
		return 10
	}
	return 5
}

// activePoints scores the worst severity among the risks.
func activePoints(rs []schema.Risk) int {
	worst := 0
	for _, r := range rs {
		p := 0
		switch r.Severity {
		case SeverityCritical, SeverityHigh:
			p = 20
		case SeverityMedium:
			p = 10
		case SeverityLow:
			p = 5
		}
		worst = max(worst, p)
	}
	return worst
}

// allChecked reports whether every kind of risk signal was checked.
func allChecked(checked []string) bool {
	for _, k := range signalKinds {
		if !slices.Contains(checked, k) {
			return false
		}
	}
	return true
}
