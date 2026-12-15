package report

import (
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

func TestSourceEntry(t *testing.T) {
	info := connector.Info{ID: "code", Roles: []connector.Role{connector.RoleRisk, connector.RoleFound},
		Tested: connector.Tested{Date: "2026-12-01", Tenant: connector.TenantOwn}}
	res := connector.Result{ID: "code", Status: connector.StatusUsed,
		Output: &connector.Output{Observations: make([]schema.Observation, 3)},
		Gaps:   []connector.Gap{{Name: "b"}, {Name: "a"}}}
	got := SourceEntry(info, res, "2026-12-14")
	want := schema.SourceEntry{ID: "code", Roles: []string{"found", "risk"}, Status: "used", Tested: "live",
		Observations: 3, Gaps: []string{"a", "b"}, LastOK: "2026-12-14"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("used:\n got  %+v\n want %+v", got, want)
	}

	untested := connector.Info{ID: "okta", Roles: []connector.Role{connector.RoleIdentity}}
	failed := SourceEntry(untested, connector.Result{Status: connector.StatusFailed,
		Problem: &connector.Problem{Code: connector.CodeCredentialRefused, Message: "no"}}, "")
	if failed.Problem != "credential_refused" || failed.Tested != "untested" || failed.Observations != 0 {
		t.Errorf("failed: got %+v", failed)
	}

	nc := SourceEntry(untested, connector.Result{Status: connector.StatusNotConnected,
		Problem: &connector.Problem{Code: connector.CodeNotConnected}}, "")
	if nc.Problem != "" || nc.Status != "not_connected" {
		t.Errorf("not_connected: got %+v", nc)
	}

	if got := SourceEntry(untested, connector.Result{Status: "weird"}, ""); got.Status != "failed" {
		t.Errorf("unknown status read %q, want failed", got.Status)
	}
}

func TestSourceEntry_Gaps(t *testing.T) {
	var gaps []connector.Gap
	for i := 0; i < 70; i++ {
		gaps = append(gaps, connector.Gap{Name: "g" + string(rune('a'+i/26)) + string(rune('a'+i%26))})
	}
	gaps = append(gaps, connector.Gap{Name: "Not Valid!"})
	got := SourceEntry(connector.Info{ID: "x"}, connector.Result{Status: connector.StatusPartial, Gaps: gaps}, "")
	if len(got.Gaps) != 64 || got.Gaps[0] != "gaa" || got.Gaps[63] != "gcl" {
		t.Errorf("got %d gaps from %v to %v, want the first 64 by name", len(got.Gaps), got.Gaps[0], got.Gaps[len(got.Gaps)-1])
	}
}

func TestSkippedEntry(t *testing.T) {
	got := SkippedEntry(connector.Info{ID: "fleet", Roles: []connector.Role{connector.RoleFound}}, "")
	want := schema.SourceEntry{ID: "fleet", Roles: []string{"found"}, Status: "skipped", Tested: "untested"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
