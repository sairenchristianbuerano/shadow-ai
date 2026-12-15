package risk

import (
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// These tests port a Console's own risk tests onto the neutral facts.

// consoleFacts is a tool on a machine, seen a week ago. A Console checks its
// own facts and reads no risk signal, so its scores are floors here.
func consoleFacts() Facts {
	return Facts{
		Confidence:     100,
		FirstSeen:      testNow.Add(-7 * day),
		Privileged:     NoneFound,
		SensitiveReach: NoneFound,
		Controls:       Controls{Read: true},
	}
}

// wantScore checks the score, the sum of the factors and the range.
func wantScore(t *testing.T, r Result, score int) {
	t.Helper()
	if r.Score != score {
		t.Errorf("Score = %d, want %d (factors %v)", r.Score, score, r.Factors)
	}
	if sum := sumOf(r.Factors); sum != r.Score {
		t.Errorf("factors sum to %d, score is %d", sum, r.Score)
	}
	if r.Score < 0 || r.Score > 100 {
		t.Errorf("Score %d out of range", r.Score)
	}
}

func TestParity_AnAgentNobodyHasLookedAt(t *testing.T) {
	r := Assess(consoleFacts(), testNow)
	wantScore(t, r, 55)
	if r.Band != BandMedium {
		t.Errorf("Band = %s, want medium", r.Band)
	}
	m := factorsOf(r.Factors)
	if m[FactorNoOwner] != 20 || m[FactorNoContract] != 20 || m[FactorTimeUngoverned] != 15 || len(m) != 3 {
		t.Errorf("factors = %v", r.Factors)
	}
}

func TestParity_EachInput(t *testing.T) {
	f := consoleFacts()
	f.Owner = OwnerConfirmed
	f.TrustablContract = true
	f.Privileged = Found
	f.SensitiveReach = Found
	r := Assess(f, testNow)
	wantScore(t, r, 55)
	m := factorsOf(r.Factors)
	if m[FactorPrivileged] != 20 || m[FactorSensitiveReach] != 20 || m[FactorTimeUngoverned] != 15 {
		t.Errorf("factors = %v", r.Factors)
	}
	if _, ok := m[FactorNoOwner]; ok {
		t.Error("no_owner present")
	}
	if _, ok := m[FactorNoContract]; ok {
		t.Error("no_contract present")
	}
}

func TestParity_AReadOnlyGrantIsReachButNotPrivilege(t *testing.T) {
	f := consoleFacts()
	f.SensitiveReach = Found
	m := factorsOf(Assess(f, testNow).Factors)
	if _, ok := m[FactorSensitiveReach]; !ok {
		t.Error("sensitive_reach missing")
	}
	if _, ok := m[FactorPrivileged]; ok {
		t.Error("privileged_access present")
	}
}

func TestParity_TimeUngovernedCountsFromTheLastProof(t *testing.T) {
	tests := []struct {
		name  string
		first time.Duration
		last  time.Duration
		want  int
	}{
		{"1 hour", time.Hour, 0, 5},
		{"2 days", 2 * day, 0, 10},
		{"8 days", 8 * day, 0, 15},
		{"40 days", 40 * day, 0, 20},
		{"old but governed an hour ago", 365 * day, time.Hour, 5},
		{"old and never governed", 365 * day, 0, 20},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := consoleFacts()
			f.FirstSeen = testNow.Add(-tc.first)
			if tc.last != 0 {
				f.LastGoverned = testNow.Add(-tc.last)
			}
			r := Assess(f, testNow)
			if got := factorsOf(r.Factors)[FactorTimeUngoverned]; got != tc.want {
				t.Errorf("time_ungoverned = %d, want %d", got, tc.want)
			}
			wantScore(t, r, sumOf(r.Factors))
		})
	}
}

func TestParity_GovernedIsNotUngoverned(t *testing.T) {
	for _, c := range []schema.Control{{Mechanism: "mcp-gateway", Strength: 3}, {Mechanism: "openshell", Strength: 4}} {
		t.Run(c.Mechanism, func(t *testing.T) {
			f := consoleFacts()
			f.TrustablContract = true
			f.Controls.Enforced = []schema.Control{c}
			r := Assess(f, testNow)
			wantScore(t, r, 20)
			m := factorsOf(r.Factors)
			if _, ok := m[FactorTimeUngoverned]; ok {
				t.Error("time_ungoverned present")
			}
			if m[FactorNoOwner] != 20 {
				t.Errorf("no_owner = %d, want 20", m[FactorNoOwner])
			}
		})
	}
}

func TestParity_ALowConfidenceDetectionCountsForLess(t *testing.T) {
	f := consoleFacts()
	f.Confidence = 40
	r := Assess(f, testNow)
	wantScore(t, r, 22)
	if got := factorsOf(r.Factors)[FactorConfidence]; got != -33 {
		t.Errorf("detection_confidence = %d, want -33", got)
	}
}

func TestParity_RetiredIsZero(t *testing.T) {
	f := consoleFacts()
	f.Retired = true
	r := Assess(f, testNow)
	wantScore(t, r, 0)
	if len(r.Factors) != 1 || r.Factors[0] != (schema.Factor{Factor: FactorRetired}) {
		t.Errorf("factors = %v", r.Factors)
	}
}

func TestParity_TheMostItCanBeIs100(t *testing.T) {
	f := consoleFacts()
	f.FirstSeen = testNow.Add(-90 * day)
	f.Privileged = Found
	f.SensitiveReach = Found
	r := Assess(f, testNow)
	wantScore(t, r, 100)
	if r.Band != BandHigh {
		t.Errorf("Band = %s, want high", r.Band)
	}
	if _, ok := factorsOf(r.Factors)[FactorCapped]; ok {
		t.Error("capped present")
	}
}
