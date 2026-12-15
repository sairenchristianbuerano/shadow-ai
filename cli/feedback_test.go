package cli

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/feedback"
)

// failingTransport fails the test on any request.
type failingTransport struct{ t *testing.T }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Error("the feedback command made a network call")
	return nil, errors.New("no network in this test")
}

func savedRecord() feedback.Record {
	return feedback.Record{Connector: "okta", Version: "1.0.0", Day: "2026-12-15", Status: "ran-with-1-retry",
		DurationMS: 1500,
		Endpoints: []feedback.Endpoint{{Method: "GET", Template: "/api/v1/apps", Pages: 3, Requests: 4, Retries: 1,
			Statuses: map[int]int{200: 3, 429: 1}, DurationMS: 1200}}}
}

// feedbackDeps gives deps over a registry with okta, the state folder they
// use, and a fresh working folder.
func feedbackDeps(t *testing.T) (deps, string, string) {
	t.Helper()
	d := testDeps(t, registryOf(t, fakeSource("okta")), machine())
	stateDir, err := d.stateDir()
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	t.Chdir(work)
	return d, stateDir, work
}

func readLog(t *testing.T, work, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(work, "trustabl-discover-feedback", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestFeedback_WritesLogAndLink(t *testing.T) {
	d, stateDir, work := feedbackDeps(t)
	if err := feedback.Save(stateDir, savedRecord()); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runDeps(d, "feedback", "okta")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "Wrote trustabl-discover-feedback/okta-2026-12-15.log\n") {
		t.Errorf("stdout does not name the file:\n%s", out)
	}
	if !strings.Contains(out, feedback.IssueURL("okta", "1.0.0", "ran-with-1-retry")+"\n") {
		t.Errorf("stdout lacks the link:\n%s", out)
	}
	if !strings.Contains(out, "Nothing was uploaded.") {
		t.Errorf("stdout does not say nothing was uploaded:\n%s", out)
	}
	log := readLog(t, work, "okta-2026-12-15.log")
	for _, want := range []string{"source: okta\n", "status: ran-with-1-retry\n", "GET /api/v1/apps pages=3 requests=4 retries=1 "} {
		if !strings.Contains(log, want) {
			t.Errorf("the file lacks %q:\n%s", want, log)
		}
	}
}

func TestFeedback_StateDirFlag(t *testing.T) {
	d, _, work := feedbackDeps(t)
	other := t.TempDir()
	if err := feedback.Save(other, savedRecord()); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runDeps(d, "feedback", "okta", "--state-dir", other)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if log := readLog(t, work, "okta-2026-12-15.log"); !strings.Contains(log, "status: ran-with-1-retry\n") {
		t.Errorf("the record in --state-dir was not used:\n%s", log)
	}
}

func TestFeedback_NoRecord(t *testing.T) {
	d, _, work := feedbackDeps(t)
	code, out, errOut := runDeps(d, "feedback", "okta")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	entries, err := os.ReadDir(filepath.Join(work, "trustabl-discover-feedback"))
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "okta-") {
		t.Fatalf("files %v, %v", entries, err)
	}
	log := readLog(t, work, entries[0].Name())
	if !strings.Contains(log, "status: not-recorded\n") || !strings.Contains(log, "No pass of this source is kept") {
		t.Errorf("file:\n%s", log)
	}
	if !strings.Contains(out, "status=not-recorded") {
		t.Errorf("the link does not say not-recorded:\n%s", out)
	}
}

func TestFeedback_LocalScan(t *testing.T) {
	d, _, work := feedbackDeps(t)
	d.stateDir = func() (string, error) {
		t.Error("the state folder was read for a local scan")
		return "", errors.New("no state folder")
	}
	for _, id := range []string{"code", "endpoint"} {
		code, out, errOut := runDeps(d, "feedback", id)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", id, code, errOut)
		}
		if !strings.Contains(out, "status=local-scan") {
			t.Errorf("%s: the link does not say local-scan:\n%s", id, out)
		}
		entries, _ := os.ReadDir(filepath.Join(work, "trustabl-discover-feedback"))
		found := false
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), id+"-") {
				found = true
				if log := readLog(t, work, e.Name()); !strings.Contains(log, "status: local-scan\n") {
					t.Errorf("%s: file:\n%s", id, log)
				}
			}
		}
		if !found {
			t.Errorf("%s: no file was written", id)
		}
	}
}

func TestFeedback_UnknownSourceNotEchoed(t *testing.T) {
	d, _, work := feedbackDeps(t)
	for _, arg := range []string{"../../x", "nope", "a/b", `..\x`, planted()} {
		code, out, errOut := runDeps(d, "feedback", arg)
		if code != 2 || !strings.Contains(errOut, "there is no source with that name") {
			t.Errorf("%q: exit %d: %s", arg, code, errOut)
		}
		if strings.Contains(out+errOut, arg) {
			t.Errorf("%q was echoed", arg)
		}
	}
	if _, err := os.Stat(filepath.Join(work, "trustabl-discover-feedback")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused id made the folder: %v", err)
	}
}

func TestFeedback_ArgumentCount(t *testing.T) {
	d, _, _ := feedbackDeps(t)
	for _, args := range [][]string{{"feedback"}, {"feedback", "okta", planted()}} {
		code, out, errOut := runDeps(d, args...)
		if code != 2 || !strings.Contains(errOut, "feedback takes one source id") {
			t.Errorf("%v: exit %d: %s", args, code, errOut)
		}
		if strings.Contains(out+errOut, planted()) {
			t.Error("an argument was echoed")
		}
	}
}

func TestFeedback_NoNetwork(t *testing.T) {
	d, stateDir, _ := feedbackDeps(t)
	if err := feedback.Save(stateDir, savedRecord()); err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	http.DefaultTransport = failingTransport{t}
	t.Cleanup(func() { http.DefaultTransport = old })
	if code, _, errOut := runDeps(d, "feedback", "okta"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
}

func TestFeedback_DamagedRecord(t *testing.T) {
	d, stateDir, work := feedbackDeps(t)
	folder := filepath.Join(stateDir, "feedback")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "okta.json"), []byte(`{"connector":`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runDeps(d, "feedback", "okta")
	if code == 0 || !strings.Contains(errOut, filepath.Join(folder, "okta.json")) {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(work, "trustabl-discover-feedback")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a damaged record still made the folder: %v", err)
	}
}

func TestFeedback_FolderIsAFile(t *testing.T) {
	d, _, work := feedbackDeps(t)
	p := filepath.Join(work, "trustabl-discover-feedback")
	if err := os.WriteFile(p, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runDeps(d, "feedback", "okta")
	if code == 0 || !strings.Contains(errOut, "is not a folder") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if raw, _ := os.ReadFile(p); string(raw) != "mine" {
		t.Error("the file in the folder's place was changed")
	}
}

func TestFeedback_ReplacesItsOwnFile(t *testing.T) {
	d, stateDir, work := feedbackDeps(t)
	if err := feedback.Save(stateDir, savedRecord()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if code, _, errOut := runDeps(d, "feedback", "okta"); code != 0 {
			t.Fatalf("run %d: exit %d: %s", i, code, errOut)
		}
	}
	if log := readLog(t, work, "okta-2026-12-15.log"); strings.Count(log, "source: okta\n") != 1 {
		t.Errorf("the file was not replaced:\n%s", log)
	}
}
