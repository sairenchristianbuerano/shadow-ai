package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/detect"
	"github.com/trustabl/shadow-ai/detect/detecttest"
	"github.com/trustabl/shadow-ai/feedback"
	"github.com/trustabl/shadow-ai/report"
	"github.com/trustabl/shadow-ai/repos"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/state"
)

// jsonReport is the part of a written report these tests read.
type jsonReport struct {
	Sources []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		LastOK string `json:"last_ok"`
	} `json:"sources"`
	Observations []struct {
		Collector string `json:"collector"`
		Kind      string `json:"kind"`
	} `json:"observations"`
}

func readJSONReport(t *testing.T, dir string) jsonReport {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, report.FileJSON))
	if err != nil {
		t.Fatal(err)
	}
	var r jsonReport
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r jsonReport) source(t *testing.T, id string) (status, lastOK string) {
	t.Helper()
	for _, s := range r.Sources {
		if s.ID == id {
			return s.Status, s.LastOK
		}
	}
	t.Fatalf("no source %q in %+v", id, r.Sources)
	return "", ""
}

func emptyDeps(t *testing.T) deps {
	t.Helper()
	return testDeps(t, registryOf(t), detecttest.Machine{GOOS: "linux", Home: t.TempDir()})
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDiscover_FormatHTML(t *testing.T) {
	out := filepath.Join(t.TempDir(), "r")
	code, _, stderr := runDeps(emptyDeps(t), "--format", "json,html", "--out", out)
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if want := "trustabl-discover: HTML is not in this build yet; use --format json,sarif\n"; stderr != want {
		t.Fatalf("stderr = %q, want %q", stderr, want)
	}
	if exists(out) {
		t.Fatal("the report folder was made")
	}
}

func TestDiscover_BadFlags(t *testing.T) {
	t.Setenv(report.TokenVariable, "")
	missing := filepath.Join(t.TempDir(), "nope")
	cases := map[string][]string{
		"schema":    {"--schema", "3"},
		"collector": {"--collector", "bad name"},
		"org":       {"--org", "nope"},
		"org name":  {"--org", "github:"},
		"repo":      {"--repo", missing},
		"no token":  {"--push", "http://example.com"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "r")
			code, _, _ := runDeps(emptyDeps(t), append(args, "--no-endpoint", "--out", out)...)
			if code != 2 {
				t.Fatalf("exit %d, want 2", code)
			}
			if exists(out) {
				t.Fatal("the report folder was made")
			}
		})
	}
}

func TestDiscover_NothingReadExits5(t *testing.T) {
	out := filepath.Join(t.TempDir(), "r")
	code, stdout, _ := runDeps(emptyDeps(t), "--no-endpoint", "--out", out)
	if code != 5 {
		t.Fatalf("exit %d, want 5", code)
	}
	for _, name := range []string{report.FileJSON, report.FileSARIF} {
		if !exists(filepath.Join(out, name)) {
			t.Errorf("%s was not written", name)
		}
	}
	if !strings.Contains(stdout, "Partial view") {
		t.Errorf("stdout lacks Partial view: %q", stdout)
	}
	r := readJSONReport(t, out)
	for _, id := range []string{"endpoint", "code"} {
		if status, _ := r.source(t, id); status != "skipped" {
			t.Errorf("%s status = %q, want skipped", id, status)
		}
	}
}

// oneSource is a registry with one source, okta, that finds one agent, and
// the machine that holds its token.
func oneSource(t *testing.T) (*connector.Registry, detecttest.Machine, func(error)) {
	t.Helper()
	f := fakeSource("okta")
	var fail error
	f.SyncFunc = func(context.Context, connector.Input) (*connector.Output, error) {
		if fail != nil {
			return nil, fail
		}
		return &connector.Output{Read: 1, Observations: []schema.Observation{{
			Kind: schema.KindAgent, Source: "platform:okta", ObservedAt: "2026-01-15T09:00:00Z",
			Layer: 3, AgentType: "builder_agent", Name: "Expense helper",
			Fingerprint: "platform:okta:agt-1", Confidence: 90,
			Evidence: schema.Evidence{"kind": "platform_record", "platform": "okta", "agent_id": "agt-1"},
			Role:     schema.RoleFound,
		}}}, nil
	}
	m := detecttest.Machine{GOOS: "linux", Home: t.TempDir(),
		Vars: map[string]string{detect.VarName("okta", "token"): "tok-" + t.Name()}}
	return registryOf(t, f), m, func(err error) { fail = err }
}

func TestDiscover_OneSource(t *testing.T) {
	reg, m, setFail := oneSource(t)
	d := testDeps(t, reg, m)
	out := filepath.Join(t.TempDir(), "r")
	code, _, stderr := runDepsAt(3, d, "--no-endpoint", "--yes", "--out", out)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	r := readJSONReport(t, out)
	if len(r.Observations) == 0 {
		t.Fatal("no observations")
	}
	for _, o := range r.Observations {
		if o.Collector != "discover" {
			t.Fatalf("collector = %q", o.Collector)
		}
	}
	status, first := r.source(t, "okta")
	if status != "used" || first == "" {
		t.Fatalf("okta = %q, last_ok %q", status, first)
	}
	dir, _ := d.stateDir()
	if _, ok, err := feedback.Load(dir, "okta"); err != nil || !ok {
		t.Fatalf("no feedback record: ok %v, err %v", ok, err)
	}

	setFail(connector.Problemf(connector.CodeProviderError, "the provider is down"))
	code, _, stderr = runDepsAt(5, d, "--no-endpoint", "--yes", "--out", out)
	if code != 5 {
		t.Fatalf("second run exit %d, want 5, stderr %q", code, stderr)
	}
	status, last := readJSONReport(t, out).source(t, "okta")
	if status != "failed" || last != first {
		t.Fatalf("second run okta = %q, last_ok %q, want failed and %q", status, last, first)
	}
}

func TestDiscover_StateLocked(t *testing.T) {
	d := emptyDeps(t)
	dir, _ := d.stateDir()
	st, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	out := filepath.Join(t.TempDir(), "r")
	code, _, stderr := runDeps(d, "--no-endpoint", "--out", out)
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr, "another run is using the state folder "+dir) {
		t.Fatalf("stderr = %q", stderr)
	}
	if exists(out) {
		t.Fatal("the report folder was made")
	}
}

func TestDiscover_DefaultRepo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("openai-agents\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for _, inTree := range []bool{true, false} {
		d := emptyDeps(t)
		d.inWorkTree = func(string) bool { return inTree }
		out := filepath.Join(t.TempDir(), "r")
		runDeps(d, "--no-endpoint", "--out", out)
		status, _ := readJSONReport(t, out).source(t, "code")
		if inTree && status == "skipped" {
			t.Errorf("in a work tree the code scan was skipped")
		}
		if !inTree && status != "skipped" {
			t.Errorf("outside a work tree the code scan was %q, want skipped", status)
		}
	}
}

func TestDiscover_OrgsReachDetection(t *testing.T) {
	m := detecttest.Machine{GOOS: "linux", Home: "/h", Vars: map[string]string{"OTHER": "x"}}.Machine()
	_, ids, err := parseOrgs([]string{"github:acme", "github:beta", "github:acme"})
	if err != nil || len(ids) != 1 || ids[0] != "github" {
		t.Fatalf("ids = %v, err %v", ids, err)
	}
	orgs, _, _ := parseOrgs([]string{"github:acme", "github:beta"})
	got := withOrgs(m, orgs)
	if v, ok := got.Getenv(detect.VarName("github", repos.OrgsSetting)); !ok || v != "acme,beta" {
		t.Fatalf("orgs = %q, %v", v, ok)
	}
	if v, ok := got.Getenv("OTHER"); !ok || v != "x" {
		t.Fatalf("other = %q, %v", v, ok)
	}
	if _, ok := got.Getenv("MISSING"); ok {
		t.Fatal("a variable that is not set was found")
	}
}

func TestDiscover_DetectionStatuses(t *testing.T) {
	var p detect.Plan
	for _, s := range []string{
		detect.StatusReady, detect.StatusMissing, detect.StatusIncomplete, detect.StatusRefused,
		detect.StatusFailed, detect.StatusNotDetected, detect.StatusLeftOut, detect.StatusNotNamed,
	} {
		p.Sources = append(p.Sources, detect.Source{ID: strings.ReplaceAll(s, " ", "-"), Status: s})
	}
	type want struct{ status, code string }
	wants := map[string]want{
		"missing":          {connector.StatusNotConnected, connector.CodeNotConnected},
		"incomplete":       {connector.StatusNotConnected, connector.CodeNotConnected},
		"refused":          {connector.StatusFailed, connector.CodeCredentialRefused},
		"detection-failed": {connector.StatusFailed, connector.CodeProviderError},
		"not-detected":     {"skipped", ""},
		"left-out":         {"skipped", ""},
		"not-named":        {"skipped", ""},
	}
	skips := planSkips(&p)
	if len(skips) != len(wants) {
		t.Fatalf("skips = %d, want %d", len(skips), len(wants))
	}
	for _, s := range skips {
		w, ok := wants[s.ID]
		if !ok {
			t.Fatalf("unexpected skip %q", s.ID)
		}
		gotCode := ""
		if s.Problem != nil {
			gotCode = s.Problem.Code
		}
		if s.Status != w.status || gotCode != w.code {
			t.Errorf("%s = %q/%q, want %q/%q", s.ID, s.Status, gotCode, w.status, w.code)
		}
	}
}

func TestDiscover_PushFailedExits6(t *testing.T) {
	reg, m, _ := oneSource(t)
	d := testDeps(t, reg, m)
	t.Setenv(report.TokenVariable, strings.Repeat("a", 32))
	out := filepath.Join(t.TempDir(), "r")
	// Nothing listens on this port, and the stand-in sleep ends the retries.
	code, _, _ := runDeps(d, "--no-endpoint", "--yes", "--out", out, "--push", "http://127.0.0.1:1")
	if code != 6 {
		t.Fatalf("exit %d, want 6", code)
	}
	if !exists(filepath.Join(out, report.FileJSON)) {
		t.Fatal("the report was not kept")
	}
}
