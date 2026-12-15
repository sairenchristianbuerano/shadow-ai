package state

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

func identifyAgents(t *testing.T, s *State, at time.Time, records ...Record) []Identity {
	t.Helper()
	out, err := s.IdentifyAgents(at, records)
	requireNoError(t, err)
	return out
}

func TestIdentifyAgents_NoStateIDComesFromKeys(t *testing.T) {
	s := New()
	got := identifyAgents(t, s, day(0), rec(sigKey, platformKey))[0]
	assertEqual(t, schema.AgentID(platformKey), got.ID, "id")
	assertEqual(t, []string(nil), got.Aliases, "aliases")
	assertTime(t, day(0), got.FirstSeen, "first seen")
}

func TestIdentifyAgents_AddedSourceKeepsID(t *testing.T) {
	s := New()
	id1 := schema.AgentID(sigKey)
	assertEqual(t, id1, identifyAgents(t, s, day(0), rec(sigKey))[0].ID, "run 1")

	got := identifyAgents(t, s, day(2), rec(sigKey, platformKey))[0]
	assertEqual(t, id1, got.ID, "run 2 id")
	assertEqual(t, []string{schema.AgentID(platformKey)}, got.Aliases, "run 2 aliases")
	assertTime(t, day(0), got.FirstSeen, "run 2 first seen")

	assertEqual(t, id1, identifyAgents(t, s, day(3), rec(platformKey))[0].ID, "run 3")
}

func TestIdentifyDevices_AddedSourceKeepsID(t *testing.T) {
	s := New()
	first, err := s.IdentifyDevices(day(0), []Record{rec(uuidKey)})
	requireNoError(t, err)
	assertEqual(t, schema.DeviceID(uuidKey), first[0].ID, "run 1")

	second, err := s.IdentifyDevices(day(1), []Record{rec(serialKey, uuidKey)})
	requireNoError(t, err)
	assertEqual(t, first[0].ID, second[0].ID, "run 2 id")
	assertEqual(t, []string{schema.DeviceID(serialKey)}, second[0].Aliases, "run 2 aliases")
}

func TestIdentifyAgents_MergeKeepsOldestID(t *testing.T) {
	s := New()
	x := identifyAgents(t, s, day(0), rec(toolKey(1)))[0].ID
	y := identifyAgents(t, s, day(3), rec(toolKey(2)))[0].ID
	got := identifyAgents(t, s, day(5), rec(toolKey(1), toolKey(2)))[0]
	assertEqual(t, x, got.ID, "id")
	assertEqual(t, []string{y}, got.Aliases, "aliases")
	assertTime(t, day(0), got.FirstSeen, "first seen")

	// The other way round: the second key was first.
	s = New()
	y = identifyAgents(t, s, day(0), rec(toolKey(2)))[0].ID
	identifyAgents(t, s, day(3), rec(toolKey(1)))
	got = identifyAgents(t, s, day(5), rec(toolKey(1), toolKey(2)))[0]
	assertEqual(t, y, got.ID, "mirror id")
	assertTime(t, day(0), got.FirstSeen, "mirror first seen")
}

func TestIdentifyAgents_MergeTieGoesToSmallerID(t *testing.T) {
	s := New()
	first := identifyAgents(t, s, day(0), rec(toolKey(1)), rec(toolKey(2)))
	want := min(first[0].ID, first[1].ID)
	got := identifyAgents(t, s, day(1), rec(toolKey(1), toolKey(2)))[0]
	assertEqual(t, want, got.ID, "id")
}

func TestIdentifyAgents_MergeWinnerHolds(t *testing.T) {
	s := New()
	x := identifyAgents(t, s, day(0), rec(toolKey(1)))[0].ID
	identifyAgents(t, s, day(3), rec(toolKey(2)))
	got := identifyAgents(t, s, day(5), rec(toolKey(1), toolKey(2)))[0]
	assertEqual(t, x, got.ID, "merge")

	got = identifyAgents(t, s, day(6), Record{Keys: []string{toolKey(1), toolKey(2)}, FirstSeen: day(-10)})[0]
	assertEqual(t, x, got.ID, "earlier source time id")
	assertTime(t, day(-10), got.FirstSeen, "earlier source time")

	got = identifyAgents(t, s, day(7), rec(toolKey(1), toolKey(2)))[0]
	assertEqual(t, x, got.ID, "next run id")
	assertTime(t, day(-10), got.FirstSeen, "next run first seen")
}

func assertNoRepeat(t *testing.T, ids []Identity, msg string) {
	t.Helper()
	seen := map[string]bool{}
	for _, id := range ids {
		for _, v := range append([]string{id.ID}, id.Aliases...) {
			if seen[v] {
				t.Errorf("%s: an id or alias appears twice", msg)
			}
			seen[v] = true
		}
	}
}

func TestIdentifyAgents_SplitAfterMergeGivesNoDuplicate(t *testing.T) {
	s := New()
	x := identifyAgents(t, s, day(0), rec(toolKey(1)))[0].ID
	z := identifyAgents(t, s, day(1), rec(toolKey(2)))[0].ID

	got := identifyAgents(t, s, day(2), rec(toolKey(1), toolKey(2), toolKey(3)))
	assertEqual(t, x, got[0].ID, "run 3 id")
	assertEqual(t, []string{z}, got[0].Aliases, "run 3 aliases")
	assertNoRepeat(t, got, "run 3")

	got = identifyAgents(t, s, day(3), rec(toolKey(1)), rec(toolKey(2), toolKey(3)))
	assertEqual(t, x, got[0].ID, "run 4 first")
	assertEqual(t, z, got[1].ID, "run 4 second")
	assertNoRepeat(t, got, "run 4")

	got = identifyAgents(t, s, day(4), rec(toolKey(3)), rec(toolKey(2)))
	assertEqual(t, x, got[0].ID, "run 5 first")
	assertEqual(t, z, got[1].ID, "run 5 second")
	assertNoRepeat(t, got, "run 5")
}

func TestIdentifyAgents_KeyKeepsFirstID(t *testing.T) {
	s := New()
	first := identifyAgents(t, s, day(1), rec(toolKey(1)), Record{Keys: []string{toolKey(2)}, FirstSeen: day(0)})
	x, y := first[0].ID, first[1].ID
	assertTime(t, day(1), first[0].FirstSeen, "x first seen")
	assertTime(t, day(0), first[1].FirstSeen, "y first seen")

	got := identifyAgents(t, s, day(2), rec(toolKey(1), toolKey(2)))[0]
	assertEqual(t, y, got.ID, "merged id")
	assertEqual(t, []string{x}, got.Aliases, "merged aliases")
	assertEqual(t, x, s.agents.keys[toolKey(1)], "key keeps its first id")
}

func TestIdentifyAgents_FirstSeenRules(t *testing.T) {
	run := func(first time.Time) Identity {
		s := New()
		return identifyAgents(t, s, day(5), Record{Keys: []string{sigKey}, FirstSeen: first})[0]
	}
	assertTime(t, day(2), run(day(2)).FirstSeen, "source before the run")
	assertTime(t, day(5), run(day(9)).FirstSeen, "source after the run")
	assertTime(t, day(5), run(time.Time{}).FirstSeen, "no source time")

	s := New()
	identifyAgents(t, s, day(1), rec(sigKey))
	assertTime(t, day(1), identifyAgents(t, s, day(4), rec(sigKey))[0].FirstSeen, "later run")

	odd := time.Date(2026, 12, 1, 9, 0, 0, 999_000_000, time.FixedZone("x", 3600))
	got := run(odd).FirstSeen
	assertEqual(t, "2026-12-01T08:00:00Z", got.Format("2006-01-02T15:04:05Z07:00"), "zone and fraction")
	assertEqual(t, time.UTC, got.Location(), "location")
}

// runStep is one run of records at a time, for the replay tests.
type runStep struct {
	at      time.Time
	records []Record
}

func shuffled(r *rand.Rand, records []Record) []Record {
	out := slices.Clone(records)
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func recordName(r Record) string {
	keys := slices.Clone(r.Keys)
	slices.Sort(keys)
	return strings.Join(keys, "|")
}

// identityByRecord runs records and indexes each answer by the record's keys.
func identityByRecord(t *testing.T, s *State, at time.Time, records []Record) map[string]Identity {
	t.Helper()
	out := identifyAgents(t, s, at, records...)
	m := make(map[string]Identity)
	for i, r := range records {
		m[recordName(r)] = out[i]
	}
	return m
}

func TestIdentifyAgents_OrderDoesNotMatter(t *testing.T) {
	runs := []runStep{
		{day(0), []Record{rec(toolKey(1)), rec(toolKey(2)), {Keys: []string{toolKey(3)}, FirstSeen: day(-2)}, rec(toolKey(4))}},
		{day(1), []Record{rec(toolKey(1), toolKey(2)), rec(toolKey(3)), rec(toolKey(5)), rec(toolKey(6), toolKey(7)), {Keys: []string{toolKey(8)}, FirstSeen: day(-1)}}},
		{day(2), []Record{rec(toolKey(1)), rec(toolKey(2), toolKey(3)), rec(toolKey(4), toolKey(5)), rec(toolKey(6)), rec(toolKey(7)), rec(toolKey(8))}},
	}
	base := New()
	var want []map[string]Identity
	for _, r := range runs {
		want = append(want, identityByRecord(t, base, r.at, r.records))
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for n := 0; n < 20; n++ {
		s := New()
		for i, r := range runs {
			got := identityByRecord(t, s, r.at, shuffled(rng, r.records))
			assertEqual(t, want[i], got, "run identities")
		}
		assertEqual(t, base.agents, s.agents, "final table")
	}
}

func cloneTable(t idTable) idTable {
	c := newIDTable()
	for id, s := range t.ids {
		v := *s
		c.ids[id] = &v
	}
	for k, v := range t.keys {
		c.keys[k] = v
	}
	return c
}

func TestIdentifyAgents_IDsNeverRepeat(t *testing.T) {
	shape := regexp.MustCompile(`^dsc_[0-9a-f]{16}$`)
	rng := rand.New(rand.NewPCG(7, 11))
	s := New()
	for i := 0; i < 60; i++ {
		at := day(0).Add(time.Duration(i) * time.Hour)
		picked := rng.Perm(40)[:1+rng.IntN(30)]
		var records []Record
		for len(picked) > 0 {
			n := min(1+rng.IntN(3), len(picked))
			r := Record{}
			for _, k := range picked[:n] {
				r.Keys = append(r.Keys, toolKey(k))
			}
			if rng.IntN(2) == 0 {
				r.FirstSeen = at.Add(-time.Duration(rng.IntN(500)) * time.Hour)
			}
			records = append(records, r)
			picked = picked[n:]
		}

		before := &State{agents: cloneTable(s.agents), devices: newIDTable()}
		got := identifyAgents(t, s, at, records...)
		assertNoRepeat(t, got, "run")
		for _, id := range got {
			if !shape.MatchString(id.ID) {
				t.Fatalf("run %d: id has a wrong shape", i)
			}
			for _, a := range id.Aliases {
				if !shape.MatchString(a) {
					t.Fatalf("run %d: alias has a wrong shape", i)
				}
			}
		}
		replay := identityByRecord(t, before, at, shuffled(rng, records))
		for j, r := range records {
			assertEqual(t, got[j], replay[recordName(r)], "replay of a shuffled run")
		}
	}
}

func TestIdentifyAgents_RefusesBadInput(t *testing.T) {
	cases := []struct {
		name string
		at   time.Time
		recs []Record
	}{
		{"no key", day(0), []Record{{}}},
		{"weak key", day(0), []Record{rec("process-name:claude")}},
		{"link only oauth client", day(0), []Record{rec("oauth-client:okta:0oa19bntll839dKi6698")}},
		{"link only image", day(0), []Record{rec("image:sha256:" + strings.Repeat("ab", 32))}},
		{"link only repo", day(0), []Record{rec("repo:github.com/acme/agents")}},
		{"device key", day(0), []Record{rec(serialKey)}},
		{"person key", day(0), []Record{rec("email:dana@corp.test")}},
		{"not a key", day(0), []Record{rec("not a key")}},
		{"key in two records", day(0), []Record{rec(oauthKey), rec(oauthKey)}},
		{"zero run time", time.Time{}, []Record{rec(sigKey)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New()
			identifyAgents(t, s, day(0), rec(entraKey))
			before := cloneTable(s.agents)
			_, err := s.IdentifyAgents(c.at, c.recs)
			if err == nil {
				t.Fatal("want an error")
			}
			msg := err.Error()
			if !strings.HasPrefix(msg, "state: ") {
				t.Errorf("error does not start with state: %q", msg)
			}
			for _, leak := range []string{"dana@corp.test", "0oa19", "not a key"} {
				if strings.Contains(msg, leak) {
					t.Errorf("error holds input text %q", leak)
				}
			}
			assertEqual(t, before, s.agents, "table after the error")
		})
	}
}

func TestIdentifyDevices_RefusesAgentAndWeakKeys(t *testing.T) {
	for _, key := range []string{sigKey, resourceKey, "device-name:ci-runner-3"} {
		s := New()
		_, err := s.IdentifyDevices(day(0), []Record{rec(key)})
		if err == nil {
			t.Errorf("want an error for %q", key)
		} else if !strings.HasPrefix(err.Error(), "state: ") {
			t.Errorf("error does not start with state: %q", err)
		}
	}
}

func TestDevicePrimaryKey(t *testing.T) {
	got, ok := devicePrimaryKey([]string{mdmKey, uuidKey, serialKey})
	assertEqual(t, serialKey, got, "serial first")
	assertEqual(t, true, ok, "serial first ok")

	got, _ = devicePrimaryKey([]string{mdmKey, uuidKey})
	assertEqual(t, uuidKey, got, "uuid over mdm")

	other := "device-serial:" + strings.Repeat("ab", 32)
	got, _ = devicePrimaryKey([]string{serialKey, other})
	assertEqual(t, other, got, "smaller serial")

	_, ok = devicePrimaryKey([]string{sigKey})
	assertEqual(t, false, ok, "no device key")
}
