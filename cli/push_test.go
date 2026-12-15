package cli

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/trustabl/shadow-ai/endpoint"
	"github.com/trustabl/shadow-ai/report"
	"github.com/trustabl/shadow-ai/report/pushtest"
	"github.com/trustabl/shadow-ai/schema"
)

// cliToken is a made-up collector token, in no real provider's format.
const cliToken = "test-collector-token-not-a-real-secret-02"

// console starts a fake Console that takes collector's reports with
// cliToken on the clock now, and sets the token for the rest of the test.
func console(t *testing.T, collector string, now time.Time) *pushtest.Server {
	t.Helper()
	t.Setenv(report.TokenVariable, cliToken)
	return pushtest.New(t, pushtest.Options{
		Tokens: map[string]string{collector: cliToken},
		Now:    func() time.Time { return now },
	})
}

// writeFile writes data to a new file and returns its path.
func writeFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// endpointFile runs the endpoint command over the fixture machine and keeps
// its report in a file.
func endpointFile(t *testing.T, now time.Time, args ...string) string {
	t.Helper()
	useEnv(t, linuxFixtureEnv(t, fixtureDir()))
	code, out, errOut := runAt(now, append([]string{"endpoint", "--person-domain", "corp.test"}, args...)...)
	if code != 0 {
		t.Fatalf("endpoint exit %d, stderr %q", code, errOut)
	}
	return writeFile(t, []byte(out))
}

// handFile writes a version 1 report for machine, written at now, with one
// agent observed at each of the times given.
func handFile(t *testing.T, machine string, now time.Time, observed ...time.Time) string {
	t.Helper()
	r := schema.Report{
		SchemaVersion: schema.Version1, Collector: "discover-endpoint",
		ReportedAt: now.UTC().Format(time.RFC3339), Machine: machine,
		Observations: []schema.Observation{},
	}
	for i, at := range observed {
		r.Observations = append(r.Observations, schema.Observation{
			SchemaVersion: schema.Version1, Kind: schema.KindAgent, Collector: "discover-endpoint",
			Source: "device:" + machine, ObservedAt: at.UTC().Format(time.RFC3339), Layer: 2,
			AgentType: "coding_agent", Name: fmt.Sprintf("Example agent %d", i),
			Fingerprint: fmt.Sprintf("process:example-agent-%d", i), Confidence: 90,
			Evidence: schema.Evidence{
				"kind": "npm_package", "package": fmt.Sprintf("@example/example-agent-%d", i), "version": "1.0.0",
			},
			Person: "dana@corp.test",
		})
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, data)
}

// noToken fails the test when out shows the collector token.
func noToken(t *testing.T, out ...string) {
	t.Helper()
	for _, s := range out {
		if strings.Contains(s, cliToken) {
			t.Errorf("output holds the collector token")
		}
	}
}

// sentGaps is the not_covered list of the first report the Console got.
func sentGaps(t *testing.T, srv *pushtest.Server) []string {
	t.Helper()
	reqs := srv.Requests()
	if len(reqs) == 0 {
		t.Fatal("the Console got no report")
	}
	var r schema.Report
	if err := json.Unmarshal(reqs[0].Body, &r); err != nil {
		t.Fatal(err)
	}
	if r.NotCovered == nil {
		return nil
	}
	return *r.NotCovered
}

func TestPush_SendsAReportFile(t *testing.T) {
	now := bundleNow(t)
	file := endpointFile(t, now)
	srv := console(t, "discover-endpoint", now)

	code, out, errOut := runAt(now, "push", file, "--to", srv.URL)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.HasPrefix(out, "The Console accepted the report: ") || strings.Count(out, "\n") != 1 {
		t.Errorf("stdout = %q, want the one success line", out)
	}
	if len(srv.Rows()) == 0 {
		t.Errorf("the Console keeps no rows")
	}
	if got := sentGaps(t, srv); !slices.Equal(got, endpoint.CollectorGaps()) {
		t.Errorf("not_covered sent = %v, want the collector's fixed list %v", got, endpoint.CollectorGaps())
	}
	noToken(t, out, errOut)
}

func TestPush_ReadsWhatPowerShellWrites(t *testing.T) {
	now := bundleNow(t)
	plain, err := os.ReadFile(handFile(t, "dev-0142", now, now))
	if err != nil {
		t.Fatal(err)
	}
	utf16Of := func(order binary.AppendByteOrder, mark []byte) []byte {
		out := slices.Clone(mark)
		for _, c := range utf16.Encode([]rune(string(plain))) {
			out = order.AppendUint16(out, c)
		}
		return out
	}
	files := map[string][]byte{
		"utf-8 with a mark":      append([]byte{0xEF, 0xBB, 0xBF}, plain...),
		"utf-16 little endian":   utf16Of(binary.LittleEndian, []byte{0xFF, 0xFE}),
		"utf-16 big endian":      utf16Of(binary.BigEndian, []byte{0xFE, 0xFF}),
		"a newline at the end":   append(slices.Clone(plain), "\r\n"...),
		"utf-8 with no mark too": plain,
	}
	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			srv := console(t, "discover-endpoint", now)
			code, out, errOut := runAt(now, "push", writeFile(t, data), "--to", srv.URL)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if out != "The Console accepted the report: 1 agent, 0 with no owner.\n" {
				t.Errorf("stdout = %q", out)
			}
		})
	}
}

func TestPush_RefusesAFileThatIsNotAReport(t *testing.T) {
	now := bundleNow(t)
	valid, err := os.ReadFile(handFile(t, "dev-0142", now, now))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"not json":       writeFile(t, []byte("hello")),
		"a list":         writeFile(t, []byte("[]")),
		"another schema": writeFile(t, []byte(`{"schema_version":"3","collector":"discover"}`)),
		"two reports":    writeFile(t, append(slices.Clone(valid), valid...)),
		"no file":        filepath.Join(t.TempDir(), "missing.json"),
	}
	for name, path := range files {
		t.Run(name, func(t *testing.T) {
			srv := console(t, "discover-endpoint", now)
			code, out, errOut := runAt(now, "push", path, "--to", srv.URL)
			if code != 2 {
				t.Errorf("exit %d, want 2; stderr %q", code, errOut)
			}
			if out != "" {
				t.Errorf("stdout = %q", out)
			}
			if n := len(srv.Requests()); n != 0 {
				t.Errorf("the Console got %d requests", n)
			}
		})
	}
}

func TestPush_ChecksItsFlagsFirst(t *testing.T) {
	now := bundleNow(t)
	file := handFile(t, "dev-0142", now, now)
	cases := []struct {
		name  string
		args  []string
		token string
		want  string
	}{
		{"no address", []string{"push", file}, cliToken, "--to"},
		{"plain http to another machine", []string{"push", file, "--to", "http://console.example.com"}, cliToken, "https"},
		{"bad collector", []string{"push", file, "--to", "https://console.example.com", "--collector", "Not_A_Name"}, cliToken, "--collector"},
		{"no token", []string{"push", file, "--to", "https://console.example.com"}, "", report.TokenVariable},
		{"no file", []string{"push", "--to", "https://console.example.com"}, cliToken, "arg"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(report.TokenVariable, tc.token)
			code, out, errOut := runAt(now, tc.args...)
			if code != 2 {
				t.Errorf("exit %d, want 2; stderr %q", code, errOut)
			}
			if out != "" {
				t.Errorf("stdout = %q", out)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr %q does not mention %q", errOut, tc.want)
			}
		})
	}
}

func TestPush_FailedPushExitsSix(t *testing.T) {
	now := bundleNow(t)
	file := handFile(t, "dev-0142", now, now)
	t.Setenv(report.TokenVariable, cliToken)
	off := pushtest.New(t, pushtest.Options{Now: func() time.Time { return now }})

	code, out, errOut := runAt(now, "push", file, "--to", off.URL)
	if code != 6 {
		t.Fatalf("exit %d, want 6; stderr %q", code, errOut)
	}
	if out != "" {
		t.Errorf("stdout = %q", out)
	}
	if !strings.Contains(errOut, "412") || !strings.Contains(errOut, "INVENTORY_COLLECTOR_TOKENS") {
		t.Errorf("stderr does not explain the 412: %q", errOut)
	}
	noToken(t, out, errOut)
}

func TestPush_PrintsRefusalsAndExitsZero(t *testing.T) {
	now := bundleNow(t)
	// The Console's clock is two minutes behind, so the second agent, seen
	// four minutes ahead, passes the check here and is refused there.
	file := handFile(t, "dev-0142", now, now, now.Add(4*time.Minute))
	srv := console(t, "discover-endpoint", now.Add(-2*time.Minute))

	code, out, errOut := runAt(now, "push", file, "--to", srv.URL)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "push: refused by the Console: observations[1]: observed_at is in the future\n"; errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if out != "The Console accepted the report: 1 agent, 0 with no owner.\n" {
		t.Errorf("stdout = %q", out)
	}
}

func TestPush_SendsUnderAnotherCollector(t *testing.T) {
	now := bundleNow(t)
	file := handFile(t, "dev-0142", now, now)
	srv := console(t, "ci-nightly", now)

	code, _, errOut := runAt(now, "push", file, "--to", srv.URL, "--collector", "ci-nightly")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	rows := srv.Rows()
	if len(rows) != 1 || rows[0].Collector != "ci-nightly" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestEndpoint_Push(t *testing.T) {
	useEnv(t, linuxFixtureEnv(t, fixtureDir()))
	now := bundleNow(t)
	srv := console(t, "discover-endpoint", now)

	code, out, errOut := runAt(now, "endpoint", "--person-domain", "corp.test", "--push", srv.URL)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, refused := schema.ParseReport([]byte(out), now); len(refused) != 0 {
		t.Errorf("stdout is not the report: %+v", refused)
	}
	if len(srv.Rows()) == 0 {
		t.Errorf("the Console keeps no rows")
	}
	lines := strings.Split(strings.TrimRight(errOut, "\n"), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[len(lines)-2], "The Console accepted the report: ") {
		t.Errorf("the success line is not just before the summary: %q", errOut)
	}
	if !strings.HasPrefix(lastLine(errOut), "endpoint: ") {
		t.Errorf("last stderr line %q", lastLine(errOut))
	}
	if got := sentGaps(t, srv); !slices.Equal(got, endpoint.CollectorGaps()) {
		t.Errorf("not_covered sent = %v, want %v", got, endpoint.CollectorGaps())
	}
	noToken(t, out, errOut)
}

func TestEndpoint_PushChecksItsFlagsBeforeScanning(t *testing.T) {
	useEnv(t, linuxFixtureEnv(t, fixtureDir()))
	cases := []struct {
		name  string
		args  []string
		token string
		want  string
	}{
		{"no token", []string{"--push", "https://console.example.com"}, "", report.TokenVariable},
		{"plain http", []string{"--push", "http://console.example.com"}, cliToken, "https"},
		{"bad collector", []string{"--collector", "Not_A_Name"}, cliToken, "--collector"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(report.TokenVariable, tc.token)
			code, out, errOut := runAt(bundleNow(t), append([]string{"endpoint"}, tc.args...)...)
			if code != 2 {
				t.Errorf("exit %d, want 2; stderr %q", code, errOut)
			}
			if out != "" {
				t.Errorf("a report was printed: %.80q", out)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr %q does not mention %q", errOut, tc.want)
			}
		})
	}
}

func TestEndpoint_FailedPushExitsSix(t *testing.T) {
	useEnv(t, linuxFixtureEnv(t, fixtureDir()))
	now := bundleNow(t)
	t.Setenv(report.TokenVariable, cliToken)
	off := pushtest.New(t, pushtest.Options{Now: func() time.Time { return now }})

	code, out, errOut := runAt(now, "endpoint", "--person-domain", "corp.test", "--push", off.URL)
	if code != 6 {
		t.Fatalf("exit %d, want 6; stderr %q", code, errOut)
	}
	if out == "" {
		t.Errorf("no report was printed")
	}
	if !strings.Contains(errOut, "412") {
		t.Errorf("stderr does not explain the 412: %q", errOut)
	}
	if !strings.HasPrefix(lastLine(errOut), "endpoint: ") {
		t.Errorf("last stderr line %q", lastLine(errOut))
	}
	noToken(t, out, errOut)
}

func TestCode_Push(t *testing.T) {
	dir := codeFixture(t)
	now := bundleNow(t)
	srv := console(t, "discover", now)

	code, out, errOut := runAt(now, "code", "--repo", dir, "--no-analyze", "--push", srv.URL)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if r := parseCodeReport(t, out); r.Collector != "discover" {
		t.Errorf("collector %q", r.Collector)
	}
	rows := srv.Rows()
	if len(rows) != 1 || rows[0].Kind != schema.KindLead || rows[0].Collector != "discover" {
		t.Errorf("rows = %+v, want the candidate lead", rows)
	}
	if lastLine(errOut) != "The Console accepted the report: 0 agents, 0 with no owner." {
		t.Errorf("last stderr line %q", lastLine(errOut))
	}
	noToken(t, out, errOut)
}

func TestCode_PushUnderAnotherCollector(t *testing.T) {
	dir := codeFixture(t)
	now := bundleNow(t)
	srv := console(t, "ci-nightly", now)

	code, out, errOut := runAt(now, "code", "--repo", dir, "--no-analyze", "--collector", "ci-nightly", "--push", srv.URL)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if r := parseCodeReport(t, out); r.Collector != "ci-nightly" {
		t.Errorf("collector %q", r.Collector)
	}
	if rows := srv.Rows(); len(rows) != 1 || rows[0].Collector != "ci-nightly" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestCode_FailedPushExitsSix(t *testing.T) {
	dir := codeFixture(t)
	now := bundleNow(t)
	t.Setenv(report.TokenVariable, cliToken)
	off := pushtest.New(t, pushtest.Options{Now: func() time.Time { return now }})

	code, out, errOut := runAt(now, "code", "--repo", dir, "--no-analyze", "--push", off.URL)
	if code != 6 {
		t.Fatalf("exit %d, want 6; stderr %q", code, errOut)
	}
	if out == "" {
		t.Errorf("no report was printed")
	}
	if !strings.Contains(lastLine(errOut), "412") {
		t.Errorf("last stderr line does not explain the 412: %q", errOut)
	}
}

// A run on the fixture machine, and a report from a machine with a default
// macOS name, reach the fake Console whole: every agent and lead of the
// version 1 form is a row, and nothing is left out or refused.
func TestPush_EndToEnd(t *testing.T) {
	now := bundleNow(t)

	t.Run("endpoint run", func(t *testing.T) {
		useEnv(t, linuxFixtureEnv(t, fixtureDir()))
		srv := console(t, "discover-endpoint", now)
		code, out, errOut := runAt(now, "endpoint", "--person-domain", "corp.test", "--push", srv.URL)
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut)
		}
		if strings.Contains(errOut, "push: ") {
			t.Errorf("something was left out or refused: %q", errOut)
		}
		rep, refused := schema.ParseReport([]byte(out), now)
		if len(refused) != 0 {
			t.Fatalf("report refused: %+v", refused)
		}
		form, left := schema.V1Form(rep, now)
		if len(left) != 0 {
			t.Errorf("the version 1 form left out %+v", left)
		}
		want := map[string]bool{}
		for _, o := range form.Observations {
			want[o.ContentSHA256()] = true
		}
		rows := srv.Rows()
		if len(rows) == 0 || len(rows) != len(want) {
			t.Fatalf("the Console keeps %d rows, want %d", len(rows), len(want))
		}
		for _, r := range rows {
			if !want[r.ContentSHA256()] {
				t.Errorf("row %q is not in the version 1 form", r.Fingerprint)
			}
		}
	})

	t.Run("default macOS name", func(t *testing.T) {
		srv := console(t, "discover-endpoint", now)
		file := handFile(t, "Sams-MacBook-Pro.local", now, now, now)
		code, out, errOut := runAt(now, "push", file, "--to", srv.URL)
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut)
		}
		if errOut != "" {
			t.Errorf("stderr = %q, want nothing left out or refused", errOut)
		}
		if out != "The Console accepted the report: 2 agents, 0 with no owner.\n" {
			t.Errorf("stdout = %q", out)
		}
		rows := srv.Rows()
		if len(rows) != 2 {
			t.Fatalf("the Console keeps %d rows, want 2", len(rows))
		}
		for _, r := range rows {
			if r.Source != "device:sams-macbook-pro.local" {
				t.Errorf("row source %q", r.Source)
			}
		}
	})
}
