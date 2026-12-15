package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/report/pushtest"
	"github.com/trustabl/shadow-ai/schema"
)

// pushToken is a made-up collector token, in no real provider's format.
const pushToken = "test-collector-token-not-a-real-secret-01"

// pushClock is the time the pre-check and the fake Console read.
var pushClock = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// pushAgent is agent n of an endpoint run on machine.
func pushAgent(n int, machine string) schema.Observation {
	name := fmt.Sprintf("example-agent-%d", n)
	return schema.Observation{
		SchemaVersion: schema.Version2, Kind: schema.KindAgent, Collector: "discover-endpoint",
		Source: "device:" + machine, ObservedAt: "2026-12-15T08:00:00Z", Layer: 2,
		AgentType: "coding_agent", Name: fmt.Sprintf("Example agent %d", n),
		Fingerprint: "process:" + name, Confidence: 90,
		Evidence:  schema.Evidence{"kind": "npm_package", "package": "@example/" + name, "version": "1.0.0"},
		Person:    "dana@corp.test",
		Connector: "endpoint", Role: schema.RoleFound,
	}
}

// pushReport is an endpoint report for machine: its device, then n agents.
func pushReport(machine string, n int) *schema.Report {
	r := &schema.Report{
		SchemaVersion: schema.Version2, Collector: "discover-endpoint",
		ReportedAt: "2026-12-15T08:30:00Z", Machine: machine,
		Observations: []schema.Observation{{
			SchemaVersion: schema.Version2, Kind: schema.KindDevice, Collector: "discover-endpoint",
			Source: "device:" + machine, ObservedAt: "2026-12-15T08:00:00Z", Confidence: 100,
			Connector: "endpoint", Role: schema.RoleFound,
		}},
	}
	for i := range n {
		r.Observations = append(r.Observations, pushAgent(i, machine))
	}
	return r
}

// grantEvidence is an oauth grant with the most scopes the schema takes, each
// long, so a few hundred observations pass 2 MiB.
func grantEvidence(n int) schema.Evidence {
	scopes := make([]string, schema.MaxScopes)
	for i := range scopes {
		scopes[i] = fmt.Sprintf("https://example.com/scope-%04d/%04d.%s", n, i, strings.Repeat("files.read.", 15))
	}
	return schema.Evidence{
		"kind": "oauth_grant", "provider": "example",
		"client_id": fmt.Sprintf("example-client-%d", n), "scopes": scopes,
	}
}

// consoleAt starts a fake Console that takes collector's reports with
// pushToken, on the given clock.
func consoleAt(t *testing.T, collector string, now time.Time) *pushtest.Server {
	t.Helper()
	return pushtest.New(t, pushtest.Options{
		Tokens: map[string]string{collector: pushToken},
		Now:    func() time.Time { return now },
	})
}

// sleeps records the waits of a push instead of waiting.
type sleeps struct{ waits []time.Duration }

func (s *sleeps) sleep(_ context.Context, d time.Duration) error {
	s.waits = append(s.waits, d)
	return nil
}

// pushTo returns options that push to srv with pushToken, and the record of
// the waits.
func pushTo(t *testing.T, address string) (PushOptions, *sleeps) {
	t.Helper()
	u, err := PushURL(address)
	if err != nil {
		t.Fatalf("PushURL: %v", err)
	}
	s := &sleeps{}
	return PushOptions{
		URL: u, Token: pushToken, Now: pushClock,
		UserAgent: "trustabl-discover/0.0.0-test", Sleep: s.sleep,
	}, s
}

// sentReport reads a request's body back.
func sentReport(t *testing.T, req pushtest.Request) schema.Report {
	t.Helper()
	var r schema.Report
	if err := json.Unmarshal(req.Body, &r); err != nil {
		t.Fatalf("request body is not a report: %v", err)
	}
	return r
}

func TestPush_SendsTheVersionOneForm(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, s := pushTo(t, srv.URL)
	r := pushReport("dev-0142", 2)

	res, err := Push(context.Background(), r, o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	reqs := srv.Requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(reqs))
	}
	got := reqs[0]
	if got.Method != http.MethodPost || got.Path != PushPath {
		t.Errorf("request = %s %s, want POST %s", got.Method, got.Path, PushPath)
	}
	if got.Authorization != "Bearer "+pushToken {
		t.Errorf("Authorization is not the bearer token")
	}
	if got.ContentType != "application/json" {
		t.Errorf("Content-Type = %q", got.ContentType)
	}
	if got.UserAgent != "trustabl-discover/0.0.0-test" {
		t.Errorf("User-Agent = %q", got.UserAgent)
	}
	form, _ := schema.V1Form(r, pushClock)
	want, err := form.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Body, want) {
		t.Errorf("body is not the canonical version 1 form:\n got %s\nwant %s", got.Body, want)
	}
	if res.Parts != 1 || res.Accepted != 2 || len(res.LeftOut) != 0 || len(res.Refused) != 0 {
		t.Errorf("result = %+v", res)
	}
	if n := len(srv.Rows()); n != 2 {
		t.Errorf("the Console keeps %d rows, want 2", n)
	}
	if len(s.waits) != 0 {
		t.Errorf("waited %v with nothing to retry", s.waits)
	}
}

func TestPush_FixesMachineNamesBeforeSending(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("Sams-MacBook-Pro.local", 1), o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(res.LeftOut) != 0 || len(res.Refused) != 0 {
		t.Errorf("left out %v, refused %v", res.LeftOut, res.Refused)
	}
	if sent := sentReport(t, srv.Requests()[0]); sent.Machine != "sams-macbook-pro.local" {
		t.Errorf("machine sent = %q", sent.Machine)
	}
	rows := srv.Rows()
	if len(rows) != 1 || rows[0].Source != "device:sams-macbook-pro.local" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestPush_SplitsAtAThousandObservations(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)
	gaps := []string{"jetbrains"}
	r := pushReport("dev-0142", 2500)
	r.NotCovered = &gaps

	res, err := Push(context.Background(), r, o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	reqs := srv.Requests()
	var sizes []int
	for _, req := range reqs {
		part := sentReport(t, req)
		sizes = append(sizes, len(part.Observations))
		if part.Collector != "discover-endpoint" || part.ReportedAt != r.ReportedAt ||
			part.Machine != "dev-0142" || part.NotCovered == nil || !slices.Equal(*part.NotCovered, gaps) {
			t.Errorf("a part lacks the report's header: %+v", part)
		}
	}
	if !slices.Equal(sizes, []int{1000, 1000, 500}) {
		t.Errorf("parts hold %v observations, want [1000 1000 500]", sizes)
	}
	if n := len(srv.Rows()); n != 2500 {
		t.Errorf("the Console keeps %d rows, want 2500", n)
	}
	if res.Parts != 3 || res.Accepted != 2500 || res.Agents != 2500 {
		t.Errorf("result = parts %d, accepted %d, agents %d", res.Parts, res.Accepted, res.Agents)
	}
}

func TestPush_KeepsEachPartUnderTwoMiB(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)
	r := pushReport("dev-0142", 0)
	for i := range 100 {
		obs := pushAgent(i, "dev-0142")
		obs.Evidence = grantEvidence(i)
		r.Observations = append(r.Observations, obs)
	}

	res, err := Push(context.Background(), r, o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	reqs := srv.Requests()
	if len(reqs) < 3 {
		t.Fatalf("requests = %d, want at least 3 for about 5 MiB", len(reqs))
	}
	for i, req := range reqs {
		if len(req.Body) > MaxPartBytes {
			t.Errorf("part %d is %d bytes, over %d", i+1, len(req.Body), MaxPartBytes)
		}
		if req.Status != http.StatusOK {
			t.Errorf("part %d answered %d", i+1, req.Status)
		}
	}
	if n := len(srv.Rows()); n != 100 || res.Accepted != 100 {
		t.Errorf("the Console keeps %d rows, accepted %d, want 100", n, res.Accepted)
	}
}

// partOf encodes form with only the observations at idx.
func partOf(t *testing.T, form *schema.Report, idx []int) []byte {
	t.Helper()
	p := *form
	p.Observations = make([]schema.Observation, 0, len(idx))
	for _, i := range idx {
		p.Observations = append(p.Observations, form.Observations[i])
	}
	b, err := p.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSplit_PacksGreedilyWithinTheLimits(t *testing.T) {
	r := pushReport("dev-0142", 0)
	for i := range 12 {
		obs := pushAgent(i, "dev-0142")
		obs.Name = "Example agent " + strings.Repeat("x", i*15)
		r.Observations = append(r.Observations, obs)
	}
	form, _ := schema.V1Form(r, pushClock)
	header := len(partOf(t, form, nil))
	maxBytes := header + 1500
	const maxObs = 4

	parts, err := split(form, maxObs, maxBytes)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	var all []int
	for k, p := range parts {
		all = append(all, p.obs...)
		if len(p.obs) == 0 || len(p.obs) > maxObs {
			t.Errorf("part %d holds %d observations", k+1, len(p.obs))
		}
		want := partOf(t, form, p.obs)
		if !bytes.Equal(p.body, want) {
			t.Errorf("part %d body is not its canonical form", k+1)
		}
		if len(p.body) > maxBytes {
			t.Errorf("part %d is %d bytes, over %d", k+1, len(p.body), maxBytes)
		}
		if k+1 < len(parts) {
			more := append(slices.Clone(p.obs), parts[k+1].obs[0])
			if len(more) <= maxObs && len(partOf(t, form, more)) <= maxBytes {
				t.Errorf("part %d could have held the next observation", k+1)
			}
		}
	}
	want := make([]int, len(form.Observations))
	for i := range want {
		want[i] = i
	}
	if !slices.Equal(all, want) {
		t.Errorf("parts hold %v, want every observation once, in order", all)
	}
	if len(parts) < 3 {
		t.Errorf("parts = %d; the limits should have split 12 observations at least 3 ways", len(parts))
	}
}

func TestSplit_EmptyFormIsOnePart(t *testing.T) {
	form, _ := schema.V1Form(pushReport("dev-0142", 0), pushClock)
	parts, err := split(form, MaxPartObservations, MaxPartBytes)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	if len(parts) != 1 || len(parts[0].obs) != 0 || !bytes.Contains(parts[0].body, []byte(`"observations":[]`)) {
		t.Errorf("parts = %+v", parts)
	}
}

func TestSplit_RefusesAnObservationThatCannotFit(t *testing.T) {
	form, _ := schema.V1Form(pushReport("dev-0142", 1), pushClock)
	header := len(partOf(t, form, nil))
	if _, err := split(form, MaxPartObservations, header+10); err == nil {
		t.Errorf("split put an observation in a part too small for it")
	}
}

func TestPush_RetriesBusyAnswersAndDroppedConnections(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	srv.Script(
		pushtest.Step{Status: http.StatusServiceUnavailable, RetryAfter: "600"},
		pushtest.Step{Status: http.StatusTooManyRequests},
		pushtest.Step{Drop: true},
		pushtest.Step{Status: http.StatusBadGateway, RetryAfter: "0"},
	)
	o, s := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 1), o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if n := len(srv.Requests()); n != 5 {
		t.Errorf("requests = %d, want 5", n)
	}
	// Retry-After is held to 1 to 60 seconds; without it the waits double.
	want := []time.Duration{60 * time.Second, 2 * time.Second, 4 * time.Second, time.Second}
	if !slices.Equal(s.waits, want) {
		t.Errorf("waits = %v, want %v", s.waits, want)
	}
	if res.Accepted != 1 || len(srv.Rows()) != 1 {
		t.Errorf("accepted %d, rows %d, want 1", res.Accepted, len(srv.Rows()))
	}
}

func TestPush_RetriesEachBusyStatus(t *testing.T) {
	for _, status := range []int{429, 502, 503, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := consoleAt(t, "discover-endpoint", pushClock)
			srv.Script(pushtest.Step{Status: status})
			o, s := pushTo(t, srv.URL)
			if _, err := Push(context.Background(), pushReport("dev-0142", 1), o); err != nil {
				t.Fatalf("Push: %v", err)
			}
			if n := len(srv.Requests()); n != 2 {
				t.Errorf("requests = %d, want 2", n)
			}
			if !slices.Equal(s.waits, []time.Duration{time.Second}) {
				t.Errorf("waits = %v, want [1s]", s.waits)
			}
		})
	}
}

func TestPush_GivesUpAfterFiveTries(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	for range 5 {
		srv.Script(pushtest.Step{Status: http.StatusServiceUnavailable})
	}
	o, s := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 1), o)
	var pe *PushError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want a PushError", err)
	}
	if pe.Status != 503 || pe.Tries != 5 || pe.Part != 1 || pe.Parts != 1 {
		t.Errorf("PushError = %+v", pe)
	}
	if n := len(srv.Requests()); n != 5 {
		t.Errorf("requests = %d, want 5", n)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	if !slices.Equal(s.waits, want) {
		t.Errorf("waits = %v, want %v", s.waits, want)
	}
	if res.Parts != 0 {
		t.Errorf("parts taken = %d, want 0", res.Parts)
	}
	if !strings.Contains(err.Error(), "5 tries") {
		t.Errorf("message does not say how often it tried: %q", err)
	}
}

func TestPush_ReportsAConsoleItCannotReach(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	address := dead.URL
	dead.Close()
	o, s := pushTo(t, address)

	_, err := Push(context.Background(), pushReport("dev-0142", 1), o)
	var pe *PushError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want a PushError", err)
	}
	if pe.Status != 0 || pe.Tries != 5 {
		t.Errorf("PushError = %+v", pe)
	}
	if len(s.waits) != 4 {
		t.Errorf("waits = %v, want 4", s.waits)
	}
	if !strings.Contains(err.Error(), "could not reach the Console") {
		t.Errorf("message = %q", err)
	}
}

func TestPush_NeverRetriesRefusals(t *testing.T) {
	cases := []struct {
		name    string
		console func(t *testing.T) *pushtest.Server
		token   string
		agents  int
		status  int
		hint    string
	}{
		{
			// The Console's clock is an hour behind, so the report time is
			// in its future: every part would be refused, so the push stops.
			name: "report refused whole",
			console: func(t *testing.T) *pushtest.Server {
				return consoleAt(t, "discover-endpoint", pushClock.Add(-time.Hour))
			},
			agents: 1001, status: 400, hint: "clock",
		},
		{
			name: "token not taken",
			console: func(t *testing.T) *pushtest.Server {
				return consoleAt(t, "discover-endpoint", pushClock)
			},
			token: "another-collector-token-not-real-0000", status: 401, hint: TokenVariable,
		},
		{
			name: "token of another collector",
			console: func(t *testing.T) *pushtest.Server {
				return consoleAt(t, "discover", pushClock)
			},
			status: 403, hint: "collector name",
		},
		{
			name: "route off",
			console: func(t *testing.T) *pushtest.Server {
				return pushtest.New(t, pushtest.Options{Now: func() time.Time { return pushClock }})
			},
			status: 412, hint: "INVENTORY_COLLECTOR_TOKENS",
		},
		{
			name: "too large",
			console: func(t *testing.T) *pushtest.Server {
				s := consoleAt(t, "discover-endpoint", pushClock)
				s.Script(pushtest.Step{Status: 413})
				return s
			},
			status: 413, hint: "too large",
		},
		{
			name: "server failed",
			console: func(t *testing.T) *pushtest.Server {
				s := consoleAt(t, "discover-endpoint", pushClock)
				s.Script(pushtest.Step{Status: 500})
				return s
			},
			status: 500, hint: "500",
		},
		{
			name: "no route there",
			console: func(t *testing.T) *pushtest.Server {
				s := consoleAt(t, "discover-endpoint", pushClock)
				s.Script(pushtest.Step{Status: 404})
				return s
			},
			status: 404, hint: "address",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := tc.console(t)
			o, s := pushTo(t, srv.URL)
			if tc.token != "" {
				o.Token = tc.token
			}
			agents := tc.agents
			if agents == 0 {
				agents = 1
			}
			_, err := Push(context.Background(), pushReport("dev-0142", agents), o)
			var pe *PushError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want a PushError", err)
			}
			if pe.Status != tc.status || pe.Tries != 1 || pe.Part != 1 {
				t.Errorf("PushError = %+v, want status %d tried once on part 1", pe, tc.status)
			}
			if n := len(srv.Requests()); n != 1 {
				t.Errorf("requests = %d, want 1", n)
			}
			if len(s.waits) != 0 {
				t.Errorf("waited %v before a refusal", s.waits)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.hint) {
				t.Errorf("message %q does not mention %q", msg, tc.hint)
			}
			if strings.Contains(msg, pushToken) || strings.Contains(msg, "another-collector-token") {
				t.Errorf("message holds the token: %q", msg)
			}
		})
	}
}

func TestPush_MapsRefusalsToTheReport(t *testing.T) {
	// The Console's clock is two minutes behind the pre-check's, so a time
	// four minutes ahead passes here and is refused there.
	srv := consoleAt(t, "discover-endpoint", pushClock.Add(-2*time.Minute))
	o, _ := pushTo(t, srv.URL)
	r := pushReport("dev-0142", 3)
	r.Observations[2].ObservedAt = "2026-12-15T09:04:00Z"

	res, err := Push(context.Background(), r, o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got := srv.Requests()[0].Status; got != http.StatusMultiStatus {
		t.Errorf("status = %d, want 207", got)
	}
	want := []schema.Refusal{{Index: 2, Field: "observed_at", Reason: schema.ReasonFuture}}
	if !slices.Equal(res.Refused, want) {
		t.Errorf("refused = %+v, want %+v", res.Refused, want)
	}
	if res.Accepted != 2 || res.Agents != 2 {
		t.Errorf("accepted %d, agents %d, want 2 and 2", res.Accepted, res.Agents)
	}
}

func TestPush_StopsAtTheFirstFailedPart(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	srv.Script(pushtest.Step{Status: http.StatusOK, Body: consoleAnswer(1000)})
	for range 5 {
		srv.Script(pushtest.Step{Status: http.StatusServiceUnavailable})
	}
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 1001), o)
	var pe *PushError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want a PushError", err)
	}
	if pe.Part != 2 || pe.Parts != 2 || res.Parts != 1 {
		t.Errorf("PushError = %+v, parts taken %d", pe, res.Parts)
	}
	if n := len(srv.Requests()); n != 6 {
		t.Errorf("requests = %d, want 6", n)
	}
	if msg := err.Error(); !strings.Contains(msg, "1 of 2 parts") || !strings.Contains(msg, "again is safe") {
		t.Errorf("message does not say what was taken: %q", msg)
	}
}

func TestPush_FollowsNoRedirect(t *testing.T) {
	second := consoleAt(t, "discover-endpoint", pushClock)
	first := consoleAt(t, "discover-endpoint", pushClock)
	first.Script(pushtest.Step{Status: http.StatusTemporaryRedirect, Location: second.URL + pushtest.Path})
	o, _ := pushTo(t, first.URL)

	_, err := Push(context.Background(), pushReport("dev-0142", 1), o)
	var pe *PushError
	if !errors.As(err, &pe) || pe.Status != http.StatusTemporaryRedirect {
		t.Fatalf("err = %v, want a PushError for the 307", err)
	}
	if n := len(second.Requests()); n != 0 {
		t.Errorf("the redirect was followed: %d requests", n)
	}
	if strings.Contains(err.Error(), second.URL) {
		t.Errorf("message names the redirect's address: %q", err)
	}
}

func TestPush_LeavesOutWhatCannotFitAndCountsIt(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)
	r := pushReport("dev-0142", 3)
	r.Observations[2].AgentType = "robot"

	res, err := Push(context.Background(), r, o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	want := []schema.Refusal{{Index: 2, Field: "agent_type", Reason: schema.ReasonUnknownValue}}
	if !slices.Equal(res.LeftOut, want) {
		t.Errorf("left out = %+v, want %+v", res.LeftOut, want)
	}
	if res.Accepted != 2 || len(srv.Rows()) != 2 {
		t.Errorf("accepted %d, rows %d, want 2", res.Accepted, len(srv.Rows()))
	}
}

func TestPush_SendsNothingWhenEveryObservationIsLeftOut(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)
	r := pushReport("dev-0142", 2)
	for i := 1; i < len(r.Observations); i++ {
		r.Observations[i].AgentType = "robot"
	}

	res, err := Push(context.Background(), r, o)
	var pe *PushError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want a PushError", err)
	}
	if n := len(srv.Requests()); n != 0 {
		t.Errorf("requests = %d; an empty report would read as a clean machine", n)
	}
	if len(res.LeftOut) != 2 {
		t.Errorf("left out = %+v, want both agents", res.LeftOut)
	}
}

func TestPush_ReportsAMachineWithNothingOnIt(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 0), o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || !bytes.Contains(reqs[0].Body, []byte(`"observations":[]`)) {
		t.Fatalf("requests = %+v, want one report with no observations", reqs)
	}
	if res.Parts != 1 || res.Agents != 0 {
		t.Errorf("result = %+v", res)
	}
}

func TestPush_SendsUnderAnotherCollector(t *testing.T) {
	srv := consoleAt(t, "ci-nightly", pushClock)
	o, _ := pushTo(t, srv.URL)
	o.Collector = "ci-nightly"
	r := pushReport("dev-0142", 1)

	if _, err := Push(context.Background(), r, o); err != nil {
		t.Fatalf("Push: %v", err)
	}
	rows := srv.Rows()
	if len(rows) != 1 || rows[0].Collector != "ci-nightly" {
		t.Errorf("rows = %+v", rows)
	}
	if r.Collector != "discover-endpoint" || r.Observations[1].Collector != "discover-endpoint" {
		t.Errorf("Push changed the caller's report")
	}
}

func TestPush_SendsTheSameGapsFromEveryMachine(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)
	o.MachineGaps = []string{"wsl", "browser_extensions", "jetbrains"}
	own := []string{"jetbrains", "other_accounts", schema.GapSignaturesStale, "skipped_label"}
	r := pushReport("dev-0142", 1)
	r.NotCovered = &own

	if _, err := Push(context.Background(), r, o); err != nil {
		t.Fatalf("Push: %v", err)
	}
	sent := sentReport(t, srv.Requests()[0])
	want := []string{"browser_extensions", "jetbrains", schema.GapSignaturesStale, "wsl"}
	if sent.NotCovered == nil || !slices.Equal(*sent.NotCovered, want) {
		t.Errorf("not_covered sent = %v, want %v", sent.NotCovered, want)
	}
	if !slices.Equal(own, []string{"jetbrains", "other_accounts", schema.GapSignaturesStale, "skipped_label"}) {
		t.Errorf("Push changed the caller's gaps: %v", own)
	}
}

func TestPush_KeepsTheGapsOfARunWithNoMachine(t *testing.T) {
	srv := consoleAt(t, "discover", pushClock)
	o, _ := pushTo(t, srv.URL)
	o.MachineGaps = []string{"jetbrains"}
	own := []string{"gitlab"}
	r := sampleReport()
	r.NotCovered = &own

	if _, err := Push(context.Background(), r, o); err != nil {
		t.Fatalf("Push: %v", err)
	}
	sent := sentReport(t, srv.Requests()[0])
	if sent.NotCovered == nil || !slices.Equal(*sent.NotCovered, own) {
		t.Errorf("not_covered sent = %v, want %v", sent.NotCovered, own)
	}
}

func TestPush_CountsAgentsFromTheAgentsBlock(t *testing.T) {
	srv := consoleAt(t, "discover", pushClock)
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), sampleReport(), o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	// Version 1 has no api_record evidence, so the cloud agent is not sent
	// and does not count.
	wantLeft := []schema.Refusal{{Index: 2, Field: "evidence.kind", Reason: schema.ReasonUnknownValue}}
	if !slices.Equal(res.LeftOut, wantLeft) {
		t.Fatalf("left out %+v, want %+v", res.LeftOut, wantLeft)
	}
	// Two listed agents (one unowned, one owned) and one unlisted agent with
	// no person. The lead is no agent.
	if res.Agents != 3 || res.Unowned != 2 {
		t.Errorf("agents %d, no owner %d, want 3 and 2", res.Agents, res.Unowned)
	}
}

func TestPush_CountsAgentsByFingerprintWithoutABlock(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	o, _ := pushTo(t, srv.URL)
	r := pushReport("dev-0142", 3)
	// Two sightings of agent 0, one with no person; agent 2 has none.
	again := pushAgent(0, "dev-0142")
	again.Person = ""
	again.Evidence = schema.Evidence{"kind": "npm_package", "package": "@example/example-agent-0", "version": "2.0.0"}
	r.Observations = append(r.Observations, again)
	r.Observations[3].Person = ""

	res, err := Push(context.Background(), r, o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if res.Agents != 3 || res.Unowned != 1 {
		t.Errorf("agents %d, no owner %d, want 3 and 1", res.Agents, res.Unowned)
	}
}

func TestPushLine(t *testing.T) {
	cases := []struct {
		res  PushResult
		want string
	}{
		{PushResult{Agents: 3, Unowned: 1}, "The Console accepted the report: 3 agents, 1 with no owner."},
		{PushResult{Agents: 1, Unowned: 0}, "The Console accepted the report: 1 agent, 0 with no owner."},
		{PushResult{}, "The Console accepted the report: 0 agents, 0 with no owner."},
	}
	for _, tc := range cases {
		if got := PushLine(tc.res); got != tc.want {
			t.Errorf("PushLine(%+v) = %q, want %q", tc.res, got, tc.want)
		}
	}
}

func TestWritePushNotes(t *testing.T) {
	res := PushResult{
		LeftOut: []schema.Refusal{
			{Index: 4, Field: "agent_type", Reason: schema.ReasonUnknownValue},
			{Index: schema.WholeReport, Field: "machine", Reason: schema.ReasonDevice},
		},
		Refused: []schema.Refusal{
			{Index: 7, Field: "observed_at", Reason: schema.ReasonFuture},
			{Index: 9, Field: "evil\x1b[31m", Reason: "two\nlines"},
			{Index: unknownIndex, Field: "name", Reason: schema.ReasonTooLong},
		},
	}
	var b bytes.Buffer
	WritePushNotes(&b, res)
	want := "push: left out: observations[4]: agent_type is not a known value\n" +
		"push: left out: machine must be a lowercase device name\n" +
		"push: refused by the Console: observations[7]: observed_at is in the future\n" +
		"push: refused by the Console: observations[9]: evil?[31m two?lines\n" +
		"push: refused by the Console: an observation it did not name: name is too long\n"
	if got := b.String(); got != want {
		t.Errorf("notes =\n%s\nwant\n%s", got, want)
	}
}

func TestPushURL(t *testing.T) {
	route := "/api/collect/inventory/observations"
	good := []struct{ in, want string }{
		{"https://console.example.com", "https://console.example.com" + route},
		{"https://console.example.com/", "https://console.example.com" + route},
		{"https://console.example.com" + route, "https://console.example.com" + route},
		{"https://example.com/trustabl", "https://example.com/trustabl" + route},
		{"  https://console.example.com:8443  ", "https://console.example.com:8443" + route},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080" + route},
		{"http://localhost:3000", "http://localhost:3000" + route},
		{"http://[::1]:8080", "http://[::1]:8080" + route},
	}
	for _, tc := range good {
		got, err := PushURL(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("PushURL(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	bad := []string{
		"",
		"console.example.com",
		"http://console.example.com",
		"ftp://console.example.com",
		"https://",
		"https://svc:secret-in-url@console.example.com",
		"https://console.example.com/?token=secret-in-url",
		"https://console.example.com/#secret-in-url",
	}
	for _, in := range bad {
		_, err := PushURL(in)
		if err == nil {
			t.Errorf("PushURL(%q) gave no error", in)
			continue
		}
		if strings.Contains(err.Error(), "secret-in-url") {
			t.Errorf("PushURL(%q) error repeats the address: %q", in, err)
		}
	}
}

func TestCheckToken(t *testing.T) {
	if got, err := CheckToken("  " + pushToken + "\n"); err != nil || got != pushToken {
		t.Errorf("CheckToken trims to %q, %v", got, err)
	}
	for _, in := range []string{"", "   ", "two words-not-a-real-token", "tab\tnot-a-real-token", "café-not-a-real-token"} {
		_, err := CheckToken(in)
		if err == nil {
			t.Errorf("CheckToken(%q) gave no error", in)
			continue
		}
		if !strings.Contains(err.Error(), TokenVariable) {
			t.Errorf("CheckToken(%q) error does not name %s: %q", in, TokenVariable, err)
		}
		if in != "" && strings.TrimSpace(in) != "" && strings.Contains(err.Error(), strings.TrimSpace(in)) {
			t.Errorf("CheckToken(%q) error repeats the token", in)
		}
	}
}

// consoleAnswer is an answer in the Console's shape: every count, zero or
// not, and the refusals.
func consoleAnswer(stored int, refused ...schema.Refusal) string {
	if refused == nil {
		refused = []schema.Refusal{}
	}
	b, err := json.Marshal(map[string]any{
		"stored": stored, "updated": 0, "duplicates": 0, "agents_created": 0, "refused": refused,
	})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// A sign-in page or a proxy that answers 200 or 207 with a body of its own
// has not stored anything, so the push fails rather than claim success.
func TestPush_RefusesAnAnswerThatIsNotTheConsoles(t *testing.T) {
	cases := []struct {
		name string
		step pushtest.Step
	}{
		{"sign-in page", pushtest.Step{Status: http.StatusOK, Body: "<html><body>Sign in to continue</body></html>"}},
		{"empty object", pushtest.Step{Status: http.StatusOK, Body: "{}"}},
		{"no body", pushtest.Step{Status: http.StatusOK, Body: " "}},
		{"counts missing", pushtest.Step{Status: http.StatusOK, Body: `{"refused":[]}`}},
		{"a negative count", pushtest.Step{Status: http.StatusOK, Body: `{"stored":-1,"updated":0,"duplicates":0}`}},
		{"207 of its own", pushtest.Step{Status: http.StatusMultiStatus, Body: `{"message":"partial"}`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := consoleAt(t, "discover-endpoint", pushClock)
			srv.Script(tc.step)
			o, _ := pushTo(t, srv.URL)

			res, err := Push(context.Background(), pushReport("dev-0142", 2), o)
			var pe *PushError
			if !errors.As(err, &pe) || pe.Status != tc.step.Status {
				t.Fatalf("err = %v, want a PushError for the %d", err, tc.step.Status)
			}
			if !strings.Contains(err.Error(), "could not be read") {
				t.Errorf("message = %q", err)
			}
			if res.Parts != 0 || res.Accepted != 0 || res.Agents != 0 {
				t.Errorf("result = %+v, want nothing taken", res)
			}
			if n := len(srv.Requests()); n != 1 {
				t.Errorf("requests = %d, want 1: such an answer is not tried again", n)
			}
		})
	}
}

// A part whose every observation the Console refused keeps nothing, but the
// other parts still go, as they would in one request: the push then reads
// like a 207.
func TestPush_GoesOnAfterAPartWithEveryObservationRefused(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	srv.Script(pushtest.Step{Status: http.StatusBadRequest, Body: consoleAnswer(0,
		schema.Refusal{Index: 0, Field: "observed_at", Reason: "is in the future"})})
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 1001), o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if n := len(srv.Requests()); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
	// The report's first observation is its device, so the part's first
	// observation is the report's second.
	want := []schema.Refusal{{Index: 1, Field: "observed_at", Reason: "is in the future"}}
	if !slices.Equal(res.Refused, want) {
		t.Errorf("Refused = %+v, want %+v", res.Refused, want)
	}
	if res.Parts != 1 || res.Accepted != 1 || res.Agents != 1 {
		t.Errorf("result = %+v, want the second part's one agent", res)
	}
}

// When the Console refused every observation of every part, nothing was
// kept and the push fails, however many parts it took.
func TestPush_FailsWhenEveryObservationIsRefused(t *testing.T) {
	for _, n := range []int{1, 1001} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			srv := consoleAt(t, "discover-endpoint", pushClock)
			srv.Script(
				pushtest.Step{Status: http.StatusBadRequest, Body: consoleAnswer(0,
					schema.Refusal{Index: 0, Field: "observed_at", Reason: "is in the future"})},
				pushtest.Step{Status: http.StatusBadRequest, Body: consoleAnswer(0,
					schema.Refusal{Index: 0, Field: "observed_at", Reason: "is in the future"})},
			)
			o, _ := pushTo(t, srv.URL)

			res, err := Push(context.Background(), pushReport("dev-0142", n), o)
			var pe *PushError
			if !errors.As(err, &pe) || pe.Status != http.StatusBadRequest {
				t.Fatalf("err = %v, want a PushError for the 400", err)
			}
			if !strings.Contains(err.Error(), "refused every observation") {
				t.Errorf("message = %q", err)
			}
			parts := (n + MaxPartObservations - 1) / MaxPartObservations
			if len(res.Refused) != parts || res.Parts != 0 || res.Accepted != 0 {
				t.Errorf("result = %+v, want %d refusals and nothing taken", res, parts)
			}
			// The report's first observation is its device.
			if parts == 2 && len(res.Refused) == 2 && res.Refused[1].Index != 1001 {
				t.Errorf("the second part's refusal points at %d, want 1001", res.Refused[1].Index)
			}
		})
	}
}

// The refusals of the parts the Console took are kept when a later part
// fails, so they are still printed.
func TestPush_KeepsRefusalsFromBeforeAFailedPart(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	srv.Script(
		pushtest.Step{Status: http.StatusMultiStatus, Body: consoleAnswer(999,
			schema.Refusal{Index: 3, Field: "observed_at", Reason: "is in the future"})},
		pushtest.Step{Status: http.StatusInternalServerError},
	)
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 1001), o)
	if err == nil || !strings.Contains(err.Error(), "1 of 2 parts") {
		t.Fatalf("err = %v, want the second part's failure", err)
	}
	want := []schema.Refusal{{Index: 4, Field: "observed_at", Reason: "is in the future"}}
	if !slices.Equal(res.Refused, want) {
		t.Errorf("Refused = %+v, want %+v", res.Refused, want)
	}
}

// A refusal that names an observation outside the part is kept and marked,
// not pinned on an observation it may not be about.
func TestPush_MarksARefusalOutsideThePart(t *testing.T) {
	srv := consoleAt(t, "discover-endpoint", pushClock)
	srv.Script(pushtest.Step{Status: http.StatusMultiStatus, Body: consoleAnswer(1,
		schema.Refusal{Index: 7, Field: "fingerprint", Reason: "is not a known value"})})
	o, _ := pushTo(t, srv.URL)

	res, err := Push(context.Background(), pushReport("dev-0142", 1), o)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(res.Refused) != 1 || res.Refused[0].Index != unknownIndex {
		t.Fatalf("Refused = %+v, want one at %d", res.Refused, unknownIndex)
	}
	var buf bytes.Buffer
	WritePushNotes(&buf, res)
	if !strings.Contains(buf.String(), "an observation it did not name") {
		t.Errorf("notes = %q", buf.String())
	}
}
