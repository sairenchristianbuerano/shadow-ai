package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

func TestCatalog_ScansPassCheckInfo(t *testing.T) {
	for _, info := range []connector.Info{codeScanInfo(), endpointScanInfo()} {
		if err := connector.CheckInfo(info); err != nil {
			t.Errorf("%s: %v", info.ID, err)
		}
		if info.Tested.Live() {
			t.Errorf("%s says it was tested live", info.ID)
		}
	}
}

func TestCatalog_ScanIDsMatchReports(t *testing.T) {
	if codeScanInfo().ID != "code" || endpointScanInfo().ID != "endpoint" {
		t.Errorf("ids %q %q", codeScanInfo().ID, endpointScanInfo().ID)
	}
}

func TestCatalog_SortedWithRegistry(t *testing.T) {
	reg := registryOf(t, fakeSource("zeta"), fakeSource("alpha"))
	var ids []string
	for _, info := range catalog(reg) {
		ids = append(ids, info.ID)
	}
	if got := strings.Join(ids, " "); got != "alpha code endpoint zeta" {
		t.Errorf("catalog order %q", got)
	}
	if got := len(catalog(nil)); got != 2 {
		t.Errorf("a nil registry gives %d entries, want the 2 scans", got)
	}
}

func TestUntestedNotice(t *testing.T) {
	var b bytes.Buffer
	untestedNotice(&b, fakeSource("okta").Info())
	want := "okta: Untested, use at your own risk. Tell us how it went: trustabl-discover feedback okta\n"
	if b.String() != want {
		t.Errorf("notice %q, want %q", b.String(), want)
	}

	b.Reset()
	live := fakeSource("slack")
	live.Meta.Tested = connector.Tested{Date: "2026-11-01", Tenant: connector.TenantTrial}
	untestedNotice(&b, live.Info())
	if b.Len() != 0 {
		t.Errorf("a live source printed %q", b.String())
	}
}

func TestCode_PrintsUntestedLabel(t *testing.T) {
	dir := codeFixture(t)
	code, out, errOut := runCLI("code", "--repo", dir, "--no-analyze")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(errOut, "code: Untested, use at your own risk. Tell us how it went: trustabl-discover feedback code\n") {
		t.Errorf("stderr lacks the label: %q", errOut)
	}
	if r := parseCodeReport(t, out); len(r.Sources) != 1 || r.Sources[0].Tested != "untested" {
		t.Errorf("sources %+v", r.Sources)
	}
}

func TestEndpoint_PrintsUntestedLabel(t *testing.T) {
	useEnv(t, linuxFixtureEnv(t, fixtureDir()))
	now := bundleNow(t)
	code, out, errOut := runAt(now, "endpoint", "--person-domain", "corp.test")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(errOut, "endpoint: Untested, use at your own risk. Tell us how it went: trustabl-discover feedback endpoint\n") {
		t.Errorf("stderr lacks the label: %q", errOut)
	}
	if !strings.HasPrefix(lastLine(errOut), "endpoint: ") || strings.Contains(lastLine(errOut), "Untested") {
		t.Errorf("the summary is no longer the last stderr line: %q", lastLine(errOut))
	}
	rep, refused := schema.ParseReport([]byte(out), now)
	if len(refused) != 0 {
		t.Fatalf("refusals %+v", refused)
	}
	if len(rep.Sources) != 1 || rep.Sources[0].Tested != "untested" {
		t.Errorf("sources %+v", rep.Sources)
	}
}
