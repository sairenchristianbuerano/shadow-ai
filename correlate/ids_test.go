package correlate

import (
	"slices"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/state"
)

func runOn(t *testing.T, st *state.State, at time.Time, inputs []Input) Result {
	t.Helper()
	res, err := Run(inputs, Options{At: at, Bundle: embedded(t), State: st})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestStatelessIDFromKeys(t *testing.T) {
	res := run(t, []Input{installOn("endpoint", "dev-0142", "claude-code", serialKey("C02ABC123XYZ"))})
	r := res.Agents[0]
	if r.ID != schema.AgentID(r.PrimaryKey) || len(r.Aliases) != 0 {
		t.Errorf("id %s primary %s aliases %v", r.ID, r.PrimaryKey, r.Aliases)
	}
}

func TestAddingSourceKeepsIDs(t *testing.T) {
	st := state.New()
	serial := serialKey("C02ABC123XYZ")
	first := runOn(t, st, testAt, []Input{installOn("endpoint", "dev-0142", "claude-code", serial)})
	grant := edit(agentOn("okta", "x", oauthKey("client-123", "dana@corp.test")), func(o *schema.Observation) {
		o.Source = "idp:okta"
		o.Layer = 4
	})
	second := runOn(t, st, testAt.Add(24*time.Hour), []Input{
		installOn("endpoint", "dev-0142", "claude-code", serial),
		installOn("fleet", "dev-0142", "claude-code", serial),
		grant,
	})
	if len(second.Agents) != 2 {
		t.Fatalf("want two records: %+v", second)
	}
	found := false
	for _, r := range second.Agents {
		if r.ID == first.Agents[0].ID {
			found = true
			if !r.FirstSeen.Equal(testAt) && !r.FirstSeen.Equal(first.Agents[0].FirstSeen) {
				t.Errorf("first seen moved: %v", r.FirstSeen)
			}
		}
	}
	if !found {
		t.Errorf("run 1 id %s is gone from run 2", first.Agents[0].ID)
	}
}

func TestDeviceMergeKeepsAgentID(t *testing.T) {
	st := state.New()
	serial, uuid := serialKey("C02ABC123XYZ"), uuidKey("4C4C4544-0035-4B10-8044-B2C04F4E4D32")
	first := runOn(t, st, testAt, []Input{
		installOn("endpoint", "dev-0142", "claude-code", serial),
		installOn("fleet", "dev-0142-mdm", "claude-code", uuid),
	})
	if len(first.Agents) != 2 {
		t.Fatalf("want two records in run 1: %+v", first)
	}
	oldIDs := []string{first.Agents[0].ID, first.Agents[1].ID}
	second := runOn(t, st, testAt.Add(24*time.Hour), []Input{
		installOn("endpoint", "dev-0142", "claude-code", serial),
		installOn("fleet", "dev-0142-mdm", "claude-code", uuid),
		installOn("jamf", "dev-0142", "claude-code", serial, uuid),
	})
	if len(second.Agents) != 1 {
		t.Fatalf("want one record after the device merge: %+v", second)
	}
	r := second.Agents[0]
	if !slices.Contains(oldIDs, r.ID) {
		t.Fatalf("id %s is not one of run 1's %v", r.ID, oldIDs)
	}
	for _, id := range oldIDs {
		if id != r.ID && !slices.Contains(r.Aliases, id) {
			t.Errorf("run 1 id %s is not an alias: %v", id, r.Aliases)
		}
	}
}
