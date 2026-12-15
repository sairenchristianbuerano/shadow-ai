package risk

import (
	"reflect"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

func allKinds() []string {
	return append([]string(nil), signalKinds...)
}

// check asserts the invariants every scored result has.
func check(t *testing.T, s scored) {
	t.Helper()
	if s.score < 0 || s.score > 100 {
		t.Errorf("score %d outside 0 to 100", s.score)
	}
	if got := sumOf(s.factors); got != s.score {
		t.Errorf("factors sum to %d, score is %d (%v)", got, s.score, s.factors)
	}
}

func wantFactors(t *testing.T, got []schema.Factor, want []schema.Factor) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("factors = %v, want %v", got, want)
	}
}

func TestBand_Edges(t *testing.T) {
	cases := []struct {
		score int
		want  string
	}{{0, BandLow}, {39, BandLow}, {40, BandMedium}, {69, BandMedium}, {70, BandHigh}, {100, BandHigh}}
	for _, c := range cases {
		if got := Band(c.score); got != c.want {
			t.Errorf("Band(%d) = %q, want %q", c.score, got, c.want)
		}
	}
}

func TestScore_WorkedExampleStrongOwner(t *testing.T) {
	f := Facts{Owner: OwnerStrong, Privileged: NoneFound, SensitiveReach: Found, FirstSeen: testNow, Confidence: 95}
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if s.score != 48 {
		t.Errorf("score = %d, want 48", s.score)
	}
	wantFactors(t, s.factors, []schema.Factor{
		{Factor: FactorNoOwner, Points: 5}, {Factor: FactorNoContract, Points: 20},
		{Factor: FactorSensitiveReach, Points: 20}, {Factor: FactorTimeUngoverned, Points: 5},
		{Factor: FactorConfidence, Points: -2},
	})
	if !reflect.DeepEqual(s.unchecked, []string{FactorActiveRisk}) {
		t.Errorf("unchecked = %v", s.unchecked)
	}
	if !s.partial {
		t.Error("want partial")
	}
	if Band(s.score) != BandMedium {
		t.Errorf("band = %s", Band(s.score))
	}
}

func TestScore_WorkedExampleWeakOwner(t *testing.T) {
	f := Facts{Owner: OwnerWeak, Privileged: NoneFound, SensitiveReach: Found, FirstSeen: testNow, Confidence: 95}
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if s.score != 53 {
		t.Errorf("score = %d, want 53", s.score)
	}
	m := factorsOf(s.factors)
	if m[FactorNoOwner] != 10 || m[FactorConfidence] != -2 {
		t.Errorf("factors = %v", s.factors)
	}
	if !s.partial || Band(s.score) != BandMedium {
		t.Errorf("partial = %v, band = %s", s.partial, Band(s.score))
	}
}

func TestScore_WorkedExampleReusedKey(t *testing.T) {
	f := Facts{
		Owner: OwnerStrong, Privileged: Found, SensitiveReach: Found,
		Risks:     []schema.Risk{{Signal: SignalCredentialReused, Severity: SeverityHigh, Sources: 1}},
		FirstSeen: testNow, Confidence: 95,
	}
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if s.score != 86 {
		t.Errorf("score = %d, want 86", s.score)
	}
	wantFactors(t, s.factors, []schema.Factor{
		{Factor: FactorNoOwner, Points: 5}, {Factor: FactorNoContract, Points: 20},
		{Factor: FactorPrivileged, Points: 20}, {Factor: FactorSensitiveReach, Points: 20},
		{Factor: FactorTimeUngoverned, Points: 5}, {Factor: FactorActiveRisk, Points: 20},
		{Factor: FactorConfidence, Points: -4},
	})
	if s.partial || len(s.unchecked) != 0 {
		t.Errorf("partial = %v, unchecked = %v", s.partial, s.unchecked)
	}
	if Band(s.score) != BandHigh {
		t.Errorf("band = %s", Band(s.score))
	}
}

func TestScore_WorkedExampleCapped(t *testing.T) {
	f := Facts{
		Owner: OwnerNone, Privileged: Found, SensitiveReach: Found,
		FirstSeen:  testNow.Add(-40 * day),
		Risks:      []schema.Risk{{Signal: SignalFinding, Severity: SeverityHigh, Sources: 1}},
		Confidence: 90,
	}
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if s.score != 90 {
		t.Errorf("score = %d, want 90", s.score)
	}
	wantFactors(t, s.factors, []schema.Factor{
		{Factor: FactorNoOwner, Points: 20}, {Factor: FactorNoContract, Points: 20},
		{Factor: FactorPrivileged, Points: 20}, {Factor: FactorSensitiveReach, Points: 20},
		{Factor: FactorTimeUngoverned, Points: 20}, {Factor: FactorActiveRisk, Points: 20},
		{Factor: FactorCapped, Points: -20}, {Factor: FactorConfidence, Points: -10},
	})
	if s.partial {
		t.Error("want not partial")
	}
	if Band(s.score) != BandHigh {
		t.Errorf("band = %s", Band(s.score))
	}
}

// base is a fact set with every danger checked and full confidence.
func base() Facts {
	return Facts{Privileged: NoneFound, SensitiveReach: NoneFound, SignalsChecked: allKinds(), FirstSeen: testNow, Confidence: 100}
}

func TestScore_OwnerTiers(t *testing.T) {
	cases := []struct {
		tier OwnerTier
		want int
	}{{OwnerNone, 20}, {OwnerWeak, 10}, {OwnerStrong, 5}, {OwnerConfirmed, 0}, {OwnerTier(9), 20}, {OwnerTier(-1), 20}}
	for _, c := range cases {
		f := base()
		f.Owner = c.tier
		s := scoreOf(f, 0, testNow, true)
		check(t, s)
		if got := factorsOf(s.factors)[FactorNoOwner]; got != c.want {
			t.Errorf("tier %d: no_owner = %d, want %d", c.tier, got, c.want)
		}
	}
}

func TestScore_ContractTiers(t *testing.T) {
	cases := []struct {
		strength int
		contract bool
		want     int
	}{{0, false, 20}, {1, false, 10}, {2, false, 10}, {3, false, 0}, {4, false, 0}, {0, true, 0}}
	for _, c := range cases {
		f := base()
		f.TrustablContract = c.contract
		s := scoreOf(f, c.strength, testNow, true)
		check(t, s)
		if got := factorsOf(s.factors)[FactorNoContract]; got != c.want {
			t.Errorf("strength %d contract %v: no_contract = %d, want %d", c.strength, c.contract, got, c.want)
		}
	}
}

func TestScore_TimeTiers(t *testing.T) {
	cases := []struct {
		ago  time.Duration
		want int
	}{
		{0, 5}, {day - time.Second, 5}, {day, 10}, {7*day - time.Second, 10},
		{7 * day, 15}, {30*day - time.Second, 15}, {30 * day, 20}, {400 * day, 20},
	}
	for _, c := range cases {
		f := base()
		f.FirstSeen = testNow.Add(-c.ago)
		s := scoreOf(f, 0, testNow, true)
		check(t, s)
		if got := factorsOf(s.factors)[FactorTimeUngoverned]; got != c.want {
			t.Errorf("ago %v: time_ungoverned = %d, want %d", c.ago, got, c.want)
		}
	}
}

func TestScore_TimeStopsOnlyUnderATrustablPolicy(t *testing.T) {
	cases := []struct{ strength, want int }{{0, 20}, {2, 20}, {3, 0}, {4, 0}}
	for _, c := range cases {
		f := base()
		f.FirstSeen = testNow.Add(-40 * day)
		s := scoreOf(f, c.strength, testNow, true)
		check(t, s)
		if got := factorsOf(s.factors)[FactorTimeUngoverned]; got != c.want {
			t.Errorf("strength %d: time_ungoverned = %d, want %d", c.strength, got, c.want)
		}
	}
}

func TestScore_TimeCountsFromLastGoverned(t *testing.T) {
	f := base()
	f.FirstSeen = testNow.Add(-365 * day)
	f.LastGoverned = testNow.Add(-time.Hour)
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if got := factorsOf(s.factors)[FactorTimeUngoverned]; got != 5 {
		t.Errorf("recent governance: time_ungoverned = %d, want 5", got)
	}
	f.LastGoverned = testNow.Add(-400 * day)
	s = scoreOf(f, 0, testNow, true)
	check(t, s)
	if got := factorsOf(s.factors)[FactorTimeUngoverned]; got != 20 {
		t.Errorf("old governance: time_ungoverned = %d, want 20", got)
	}
}

func TestScore_FirstSeenAfterTheRunStartedIsFresh(t *testing.T) {
	f := base()
	f.FirstSeen = testNow.Add(30 * time.Second)
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if got := factorsOf(s.factors)[FactorTimeUngoverned]; got != 5 {
		t.Errorf("time_ungoverned = %d, want 5", got)
	}
}

func TestScore_UnknownFirstSeenCountsAsLongest(t *testing.T) {
	f := base()
	f.FirstSeen = time.Time{}
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if got := factorsOf(s.factors)[FactorTimeUngoverned]; got != 20 {
		t.Errorf("time_ungoverned = %d, want 20", got)
	}
}

func risks(sev ...string) []schema.Risk {
	var rs []schema.Risk
	for _, s := range sev {
		rs = append(rs, schema.Risk{Signal: SignalFinding, Severity: s, Sources: 1})
	}
	return rs
}

func TestScore_ActiveRiskTiers(t *testing.T) {
	cases := []struct {
		name string
		sev  []string
		want int
	}{
		{"none", nil, 0}, {"low", []string{"low"}, 5}, {"medium", []string{"medium"}, 10},
		{"high", []string{"high"}, 20}, {"critical", []string{"critical"}, 20},
		{"low and medium", []string{"low", "medium"}, 10},
		{"medium and critical", []string{"medium", "critical"}, 20},
		{"info", []string{"info"}, 0}, {"unknown word", []string{"severe"}, 0},
	}
	for _, c := range cases {
		f := base()
		f.Risks = risks(c.sev...)
		s := scoreOf(f, 0, testNow, true)
		check(t, s)
		if got := factorsOf(s.factors)[FactorActiveRisk]; got != c.want {
			t.Errorf("%s: active_risk = %d, want %d", c.name, got, c.want)
		}
	}
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestScore_ActiveRiskCheckedOnlyWhenEveryKindWas(t *testing.T) {
	f := base()
	s := scoreOf(f, 0, testNow, true)
	if has(s.unchecked, FactorActiveRisk) {
		t.Error("all kinds checked: active_risk should be checked")
	}

	f = base()
	f.SignalsChecked = []string{SignalFinding}
	s = scoreOf(f, 0, testNow, true)
	if !has(s.unchecked, FactorActiveRisk) {
		t.Error("one kind checked: active_risk should be unchecked")
	}

	f = base()
	f.SignalsChecked = []string{SignalFinding}
	f.Risks = risks(SeverityMedium)
	s = scoreOf(f, 0, testNow, true)
	check(t, s)
	if factorsOf(s.factors)[FactorActiveRisk] != 10 || !has(s.unchecked, FactorActiveRisk) {
		t.Errorf("medium with one kind: factors %v unchecked %v", s.factors, s.unchecked)
	}

	f = base()
	f.SignalsChecked = nil
	f.Risks = risks(SeverityHigh)
	s = scoreOf(f, 0, testNow, true)
	check(t, s)
	if factorsOf(s.factors)[FactorActiveRisk] != 20 || has(s.unchecked, FactorActiveRisk) {
		t.Errorf("high with nothing checked: factors %v unchecked %v", s.factors, s.unchecked)
	}
}

func unknownDanger() Facts {
	return Facts{Owner: OwnerConfirmed, TrustablContract: true, FirstSeen: testNow, Confidence: 100}
}

func TestScore_UncheckedDangerAddsNothing(t *testing.T) {
	s := scoreOf(unknownDanger(), 0, testNow, true)
	check(t, s)
	wantFactors(t, s.factors, []schema.Factor{{Factor: FactorTimeUngoverned, Points: 5}})
	want := []string{FactorPrivileged, FactorSensitiveReach, FactorActiveRisk}
	if !reflect.DeepEqual(s.unchecked, want) {
		t.Errorf("unchecked = %v, want %v", s.unchecked, want)
	}
	if !s.partial {
		t.Error("want partial")
	}
}

func TestScore_FloorUnderFortyIsLow(t *testing.T) {
	s := scoreOf(unknownDanger(), 0, testNow, true)
	if s.score != 5 || !s.partial || Band(s.score) != BandLow {
		t.Errorf("score %d partial %v band %s", s.score, s.partial, Band(s.score))
	}
}

func TestScore_PartialOnlyWhenTheScoreCouldRise(t *testing.T) {
	f := Facts{Owner: OwnerNone, Privileged: Found, SensitiveReach: Found, FirstSeen: testNow.Add(-40 * day), Confidence: 100}
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if _, capped := factorsOf(s.factors)[FactorCapped]; s.score != 100 || capped {
		t.Errorf("score %d factors %v", s.score, s.factors)
	}
	if !reflect.DeepEqual(s.unchecked, []string{FactorActiveRisk}) || s.partial {
		t.Errorf("unchecked %v partial %v", s.unchecked, s.partial)
	}

	s = scoreOf(Facts{FirstSeen: testNow, Confidence: 0}, 0, testNow, true)
	check(t, s)
	if s.score != 0 || s.partial {
		t.Errorf("score %d partial %v", s.score, s.partial)
	}
}

func TestScore_ConfidenceRoundsDown(t *testing.T) {
	cases := []struct{ conf, cut, score int }{{95, -2, 53}, {40, -33, 22}, {100, 0, 55}}
	for _, c := range cases {
		f := base()
		f.FirstSeen = testNow.Add(-7 * day)
		f.Confidence = c.conf
		s := scoreOf(f, 0, testNow, true)
		check(t, s)
		if s.score != c.score || factorsOf(s.factors)[FactorConfidence] != c.cut {
			t.Errorf("confidence %d: score %d cut %d, want %d and %d", c.conf, s.score, factorsOf(s.factors)[FactorConfidence], c.score, c.cut)
		}
	}
}

func TestScore_RetiredIsZero(t *testing.T) {
	f := Facts{
		Owner: OwnerNone, Privileged: Found, SensitiveReach: Found, FirstSeen: testNow.Add(-40 * day),
		Risks: risks(SeverityHigh), Confidence: 90, Retired: true,
	}
	s := scoreOf(f, 0, testNow, true)
	if s.score != 0 || s.partial || len(s.unchecked) != 0 {
		t.Errorf("score %d partial %v unchecked %v", s.score, s.partial, s.unchecked)
	}
	wantFactors(t, s.factors, []schema.Factor{{Factor: FactorRetired, Points: 0}})
}

func TestScore_WithoutAge(t *testing.T) {
	f := base()
	f.Privileged = Found
	f.FirstSeen = testNow.Add(-40 * day)
	with := scoreOf(f, 0, testNow, true)
	check(t, with)
	if with.score != 80 || factorsOf(with.factors)[FactorTimeUngoverned] != 20 {
		t.Errorf("with age: %d %v", with.score, with.factors)
	}
	without := scoreOf(f, 0, testNow, false)
	check(t, without)
	if _, ok := factorsOf(without.factors)[FactorTimeUngoverned]; ok || without.score != 60 {
		t.Errorf("without age: %d %v", without.score, without.factors)
	}
	f.FirstSeen = time.Time{}
	again := scoreOf(f, 0, time.Time{}, false)
	if !reflect.DeepEqual(again, without) {
		t.Errorf("without age differs: %v vs %v", again, without)
	}
}

func TestScore_OutOfRangeInputs(t *testing.T) {
	f := base()
	f.Owner = OwnerNone
	f.Confidence = 150
	s := scoreOf(f, 0, testNow, true)
	check(t, s)
	if _, ok := factorsOf(s.factors)[FactorConfidence]; ok {
		t.Errorf("confidence 150 made a factor: %v", s.factors)
	}

	f.Confidence = -5
	s = scoreOf(f, 0, testNow, true)
	check(t, s)
	raw := 20 + 20 + 5
	if s.score != 0 || factorsOf(s.factors)[FactorConfidence] != -raw {
		t.Errorf("confidence -5: score %d factors %v", s.score, s.factors)
	}

	f = base()
	f.Privileged = Check(9)
	s = scoreOf(f, 0, testNow, true)
	check(t, s)
	if _, ok := factorsOf(s.factors)[FactorPrivileged]; ok || !has(s.unchecked, FactorPrivileged) {
		t.Errorf("Check(9): factors %v unchecked %v", s.factors, s.unchecked)
	}
}
