package fleet

import (
	"slices"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
)

func TestInfo(t *testing.T) {
	info := fleetConnector{}.Info()
	if err := connector.CheckInfo(info); err != nil {
		t.Fatalf("CheckInfo: %v", err)
	}
	if info.ID != "fleet" {
		t.Errorf("ID = %q", info.ID)
	}
	if !slices.Equal(info.Roles, []connector.Role{connector.RoleFound}) {
		t.Errorf("Roles = %v", info.Roles)
	}
	if info.Category != connector.CategoryDevice {
		t.Errorf("Category = %q", info.Category)
	}
	if info.Mode != connector.ModeSnapshot {
		t.Errorf("Mode = %q", info.Mode)
	}
	if info.Tested != (connector.Tested{Date: "2026-12-17", Tenant: connector.TenantSelfHosted}) {
		t.Errorf("Tested = %+v", info.Tested)
	}
	if !slices.Equal(info.Gaps, []string{"agent-parts", "mcp-configs", "processes"}) {
		t.Errorf("Gaps = %v", info.Gaps)
	}
	wantProbes := []connector.Probe{
		{Kind: connector.ProbeFile, Name: "~/.fleet/config"},
		{Kind: connector.ProbeCommand, Name: "fleetctl"},
	}
	if !slices.Equal(info.Probes, wantProbes) {
		t.Errorf("Probes = %v", info.Probes)
	}
	if !slices.Equal(info.Budgets, []connector.Budget{{API: "fleet", Requests: 5000}}) {
		t.Errorf("Budgets = %v", info.Budgets)
	}
	field, reason := connector.CheckSettings(info.Spec,
		map[string]string{"url": "https://fleet.corp.test"},
		map[string]string{"token": "abc"})
	if field != "" || reason != "" {
		t.Errorf("CheckSettings = %q, %q", field, reason)
	}
}

func TestCheckURL(t *testing.T) {
	good := []string{"https://fleet.corp.test", "http://127.0.0.1:8080/fleet"}
	for _, v := range good {
		if why := checkURL(v); why != "" {
			t.Errorf("checkURL(%q) = %q, want none", v, why)
		}
	}
	bad := []string{
		"fleet.corp.test",
		"ftp://fleet.corp.test",
		"https://u:p@fleet.corp.test",
		"https://fleet.corp.test/?a=1",
		"https://fleet.corp.test/#x",
		"https://",
		"https://fleet.corp.test/a b",
	}
	for _, v := range bad {
		why := checkURL(v)
		if why == "" {
			t.Errorf("checkURL(%q) gave no reason", v)
		}
		if strings.Contains(why, v) {
			t.Errorf("checkURL(%q) repeats its input: %q", v, why)
		}
	}
}

func TestCheckToken(t *testing.T) {
	if why := checkToken("abcDEF123+/="); why != "" {
		t.Errorf("checkToken good = %q", why)
	}
	bad := []string{"two words", "line\nbreak", strings.Repeat("a", 4097)}
	for _, v := range bad {
		why := checkToken(v)
		if why == "" {
			t.Errorf("checkToken(%.10q) gave no reason", v)
		}
		if strings.Contains(why, v) {
			t.Errorf("checkToken(%.10q) repeats its input", v)
		}
	}
}
