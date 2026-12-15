package report

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

func TestRecommend_Sample(t *testing.T) {
	r := sampleReport()
	got := Recommend(r, sampleCatalog())
	want := []schema.Recommendation{
		{Column: "found", Agents: 2, Connectors: []string{"endpoint", "fleet", "github", "google-workspace"}},
		{Column: "owner", Agents: 3, Connectors: []string{"endpoint", "entra", "google-workspace", "okta"}},
		{Column: "touches", Agents: 2, Connectors: []string{"entra", "github"}},
		{Column: "risks", Agents: 2, Connectors: []string{"gitguardian"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Recommend:\n got  %+v\n want %+v", got, want)
	}
}

// blankOwners builds n agents of which blank have no owner checked.
func blankOwners(n, blank int) *schema.Report {
	r := &schema.Report{}
	for i := 0; i < n; i++ {
		a := schema.Agent{ID: fmt.Sprintf("dsc_%016x", i)}
		if i < blank {
			a.NotChecked = []string{"owner"}
		}
		r.Agents = append(r.Agents, a)
	}
	return r
}

func TestRecommend_Threshold(t *testing.T) {
	cat := sampleCatalog()
	if got := Recommend(blankOwners(8, 1), cat); len(got) != 0 {
		t.Errorf("1 of 8 blank gave %+v, want none", got)
	}
	got := Recommend(blankOwners(8, 2), cat)
	if len(got) != 1 || got[0].Column != "owner" || got[0].Agents != 2 {
		t.Errorf("2 of 8 blank gave %+v, want one owner entry with 2 agents", got)
	}
}

func TestRecommend_NoAgents(t *testing.T) {
	got := Recommend(&schema.Report{}, sampleCatalog())
	want := []schema.Recommendation{{Column: "found", Agents: 0,
		Connectors: []string{"code", "endpoint", "fleet", "github", "google-workspace"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Recommend:\n got  %+v\n want %+v", got, want)
	}
	r := &schema.Report{}
	for _, id := range []string{"code", "endpoint", "fleet", "github", "google-workspace"} {
		r.Sources = append(r.Sources, schema.SourceEntry{ID: id, Status: "used"})
	}
	if got := Recommend(r, sampleCatalog()); len(got) != 0 {
		t.Errorf("every found connector used gave %+v, want none", got)
	}
}

func TestRecommend_NoConnectorLeft(t *testing.T) {
	r := sampleReport()
	r.Sources = append(r.Sources, schema.SourceEntry{ID: "gitguardian", Status: "used"})
	for _, rec := range Recommend(r, sampleCatalog()) {
		if rec.Column == "risks" {
			t.Errorf("risks column kept with no connector left: %+v", rec)
		}
	}
}

func TestRecommend_CapsAt64(t *testing.T) {
	var cat []connector.Info
	for i := 0; i < 70; i++ {
		cat = append(cat, connector.Info{
			ID: fmt.Sprintf("c%03d", i), Roles: []connector.Role{connector.RoleFound},
			Free: i >= 6, // c000 to c005 are paid and fall outside the cap
		})
	}
	got := Recommend(&schema.Report{}, cat)
	if len(got) != 1 || len(got[0].Connectors) != 64 {
		t.Fatalf("got %+v, want one entry with 64 connectors", got)
	}
	for _, id := range got[0].Connectors {
		if id < "c006" {
			t.Errorf("paid connector %s kept over a free one", id)
		}
	}
}

func TestRecommend_NoChange(t *testing.T) {
	r := sampleReport()
	before := len(r.Sources)
	Recommend(r, sampleCatalog())
	if len(r.Sources) != before || r.Recommendations != nil {
		t.Error("Recommend changed its input")
	}
}
