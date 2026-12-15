package feedback

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
)

func TestStatusSlug(t *testing.T) {
	for _, c := range []struct {
		status, code string
		retries      int
		want         string
	}{
		{"used", "", 0, "ran"},
		{"used", "", 1, "ran-with-1-retry"},
		{"used", "", 3, "ran-with-3-retries"},
		{"partial", "", 0, "partial"},
		{"partial", "", 2, "partial-with-2-retries"},
		{"failed", "credential_refused", 0, "failed-credential-refused"},
		{"failed", "rate_limited", 3, "failed-rate-limited"},
		{"failed", "", 0, "failed"},
		{"failed", "Not A Code!", 0, "failed"},
		{"not_connected", "not_connected", 0, "not-connected"},
		{"something else", "", 0, "unknown"},
	} {
		if got := statusSlug(c.status, c.code, c.retries); got != c.want {
			t.Errorf("statusSlug(%q, %q, %d) = %q, want %q", c.status, c.code, c.retries, got, c.want)
		}
	}
}

func TestRedactTemplate(t *testing.T) {
	for in, want := range map[string]string{
		"/api/v1/apps":                                      "/api/v1/apps",
		"/oauth2/v1/token":                                  "/oauth2/v1/token",
		"/api/data/v9.2/bots":                               "/api/data/v9.2/bots",
		"/{tenant}/oauth2/v2.0/token":                       "/{tenant}/oauth2/v2.0/token",
		"/2.0/repositories/{workspace}":                     "/2.0/repositories/{workspace}",
		"/admin.apps.approved.list":                         "/admin.apps.approved.list",
		"/admin/directory/v1/users/{id}/tokens":             "/admin/directory/v1/users/{id}/tokens",
		"/{}/{}":                                            "/{}/{}",
		"/api/v1/fleet/hosts/4242":                          "/api/v1/fleet/hosts/{}",
		"/users/0b1e3c5a-7d2f-4c1e-9a3b-5e6f7a8b9c0d/roles": "/users/{}/roles",
		"/users/dana@corp.test":                             "/users/{}",
		"/apps/{bad value}":                                 "/apps/{}",
		"/apps/{abc12345}":                                  "/apps/{}",
		"/users/{dana.lee}":                                 "/users/{}",
		"/repos/{owner}/{repo}/git/trees/{ref}":             "/repos/{owner}/{repo}/git/trees/{ref}",
		"/apps/a%2Fb":                                       "/apps/{}",
		"":                                                  "/",
		"apps/list":                                         "/apps/list",
		"/" + strings.Repeat("a", 300):                      "/{}",
	} {
		if got := redactTemplate(in); got != want {
			t.Errorf("redactTemplate(%q) = %q, want %q", in, got, want)
		}
	}
}

// pass runs one fake connector through a real Runner against srv.
func pass(t *testing.T, sync func(context.Context, connector.Input) (*connector.Output, error)) connector.Result {
	t.Helper()
	f := connectortest.NewFake("acme")
	f.SyncFunc = sync
	runner := connector.Runner{Client: connectortest.Options(), Now: func() time.Time { return connectortest.Now }}
	results, err := runner.Run(context.Background(), []connector.Job{{Connector: f}})
	if err != nil || len(results) != 1 {
		t.Fatalf("run = %d results, %v", len(results), err)
	}
	return results[0]
}

func TestFromResult_RealPass(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	res := pass(t, func(ctx context.Context, in connector.Input) (*connector.Output, error) {
		var out struct{}
		if _, err := in.Client.GetJSON(ctx, connector.Request{URL: srv.URL + "/api/v1/apps", Template: "/api/v1/apps", API: "acme"}, &out); err != nil {
			return nil, err
		}
		return &connector.Output{Read: 1}, nil
	})
	r := FromResult(res, "1.0.0", connectortest.Now)
	if r.Connector != "acme" || r.Version != "1.0.0" || r.Day != "2026-01-15" || r.Status != "ran-with-1-retry" {
		t.Errorf("record %+v", r)
	}
	if len(r.Endpoints) != 1 {
		t.Fatalf("endpoints %+v", r.Endpoints)
	}
	e := r.Endpoints[0]
	if e.Method != "GET" || e.Template != "/api/v1/apps" || e.Requests != 2 || e.Retries != 1 || e.Pages != 1 ||
		e.Statuses[200] != 1 || e.Statuses[429] != 1 {
		t.Errorf("endpoint %+v", e)
	}
}

func TestFromResult_Failed(t *testing.T) {
	res := pass(t, func(context.Context, connector.Input) (*connector.Output, error) {
		return nil, connector.Problemf(connector.CodeCredentialRefused, "the token was refused")
	})
	r := FromResult(res, "dev", connectortest.Now)
	if r.Status != "failed-credential-refused" || r.Problem != "credential_refused" || len(r.Endpoints) != 0 {
		t.Errorf("record %+v", r)
	}
}

func TestPrivacy_PlantedValues(t *testing.T) {
	const (
		header = "planted-header-value-5150"
		body   = "planted-body-text-5150"
		token  = "planted-query-token-5150"
		bearer = "planted-bearer-5150"
		record = "rec-8361944"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Planted", header)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/members") {
			_, _ = w.Write([]byte(`{"secret":"` + body + `","id":"` + record + `"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"` + body + ` ` + record + `"}`))
	}))
	defer srv.Close()
	res := pass(t, func(ctx context.Context, in connector.Input) (*connector.Output, error) {
		hdr := http.Header{"Authorization": {"Bearer " + bearer}}
		var out map[string]any
		if _, err := in.Client.GetJSON(ctx, connector.Request{
			URL: srv.URL + "/api/v1/apps/" + record + "/members?token=" + token, Template: "/api/v1/apps/{id}/members",
			API: "acme", Header: hdr,
		}, &out); err != nil {
			return nil, err
		}
		// A connector bug: the template carries the record id.
		_, _ = in.Client.GetJSON(ctx, connector.Request{
			URL: srv.URL + "/api/v1/apps/" + record, Template: "/api/v1/apps/" + record, API: "acme", Header: hdr,
		}, &out)
		return &connector.Output{Read: 1}, nil
	})
	r := FromResult(res, "1.0.0", connectortest.Now)
	if len(r.Endpoints) != 2 {
		t.Fatalf("endpoints %+v", r.Endpoints)
	}

	dir := t.TempDir()
	if err := Save(dir, r); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(dir, "feedback", "acme.json"))
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	if err := WriteLog(&log, r, "linux/amd64"); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	for name, text := range map[string]string{"saved record": string(saved), "log": log.String()} {
		for _, planted := range []string{header, body, token, bearer, record, "8361944", host, "127.0.0.1"} {
			if strings.Contains(text, planted) {
				t.Errorf("the %s holds %q:\n%s", name, planted, text)
			}
		}
	}
	if !strings.Contains(log.String(), "GET /api/v1/apps/{} ") || !strings.Contains(log.String(), "GET /api/v1/apps/{id}/members ") {
		t.Errorf("log lacks the redacted endpoints:\n%s", log.String())
	}
}

func TestClean_KeepsOnlySafeValues(t *testing.T) {
	r := Record{
		Connector: "acme", Version: "1.0.0 evil", Day: "yesterday", Status: "Ran OK", Problem: "Bad Code",
		Gaps:       []string{"no-public-api", "has space", "../x"},
		DurationMS: -5,
		Endpoints: []Endpoint{{
			Method: "get it", Template: "/a/123456", Requests: -1, Retries: 2,
			Statuses: map[int]int{200: 1, 999: 4, -1: 2},
			Codes:    map[string]int{"E0000047": 1, "has space": 2, "f1a2k3e4p5l6a7n8t9e0d1v2a3l4u5e6": 3},
		}},
	}.clean()
	if r.Version != "unknown" || r.Day != "" || r.Status != "unknown" || r.Problem != "" || r.DurationMS != 0 {
		t.Errorf("record %+v", r)
	}
	if len(r.Gaps) != 1 || r.Gaps[0] != "no-public-api" {
		t.Errorf("gaps %v", r.Gaps)
	}
	e := r.Endpoints[0]
	if e.Method != "OTHER" || e.Template != "/a/{}" || e.Requests != 0 || e.Retries != 0 {
		t.Errorf("endpoint %+v", e)
	}
	if len(e.Statuses) != 1 || e.Statuses[200] != 1 {
		t.Errorf("statuses %v", e.Statuses)
	}
	if e.Codes["E0000047"] != 1 || e.Codes["other"] != 5 || len(e.Codes) != 2 {
		t.Errorf("codes %v", e.Codes)
	}
}

func TestSave_RefusesBadID(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"", "../x", "a/b", "Acme", `a\b`} {
		if err := Save(dir, Record{Connector: id}); err == nil {
			t.Errorf("Save took the id %q", id)
		}
		if _, _, err := Load(dir, id); err == nil {
			t.Errorf("Load took the id %q", id)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("something was written: %v", entries)
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := Record{Connector: "acme", Version: "1.0.0", Day: "2026-12-15", Status: "ran-with-1-retry",
		Gaps: []string{"no-public-api"}, DurationMS: 1500,
		Endpoints: []Endpoint{{Method: "GET", Template: "/api/v1/apps", Pages: 3, Requests: 4, Retries: 1,
			Statuses: map[int]int{200: 3, 429: 1}, Codes: map[string]int{"E0000047": 1}, DurationMS: 1200}}}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	// A second save replaces the first.
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Load(dir, "acme")
	if err != nil || !ok {
		t.Fatalf("load: %v %v", ok, err)
	}
	if got.Status != want.Status || got.DurationMS != 1500 || len(got.Endpoints) != 1 ||
		got.Endpoints[0].Statuses[429] != 1 || got.Endpoints[0].Codes["E0000047"] != 1 {
		t.Errorf("got %+v", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "feedback")); len(entries) != 1 {
		t.Errorf("the folder holds %d files, want the record only", len(entries))
	}
}

func TestLoad_None(t *testing.T) {
	dir := t.TempDir()
	if _, ok, err := Load(dir, "acme"); ok || err != nil {
		t.Errorf("no folder: %v %v", ok, err)
	}
	if err := os.Mkdir(filepath.Join(dir, "feedback"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Load(dir, "acme"); ok || err != nil {
		t.Errorf("no record: %v %v", ok, err)
	}
}

func plant(t *testing.T, dir, name, content string) string {
	t.Helper()
	folder := filepath.Join(dir, "feedback")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(folder, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad_Refuses(t *testing.T) {
	for name, content := range map[string]string{
		"damaged":         `{"connector":"acme",`,
		"unknown field":   `{"connector":"acme","token":"x"}`,
		"other connector": `{"connector":"zeta"}`,
		"trailing data":   `{"connector":"acme"} {}`,
		"too large":       `{"connector":"acme","gaps":["` + strings.Repeat("a", maxRecordBytes) + `"]}`,
	} {
		dir := t.TempDir()
		p := plant(t, dir, "acme.json", content)
		_, ok, err := Load(dir, "acme")
		if err == nil || ok {
			t.Errorf("%s: loaded", name)
			continue
		}
		if !strings.Contains(err.Error(), p) {
			t.Errorf("%s: the error does not name the file: %v", name, err)
		}
	}
}

func TestSave_CapsTheRecord(t *testing.T) {
	r := Record{Connector: "acme", Status: "ran"}
	for i := 0; i < 500; i++ {
		r.Endpoints = append(r.Endpoints, Endpoint{Method: "GET", Template: "/api/v1/" + strings.Repeat("x", 100),
			Codes: map[string]int{"E0000047": 1, "E0000048": 1, "E0000049": 1}})
	}
	dir := t.TempDir()
	if err := Save(dir, r); err != nil {
		t.Fatal(err)
	}
	got, _, err := Load(dir, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Endpoints) > maxEndpoints || len(got.Endpoints)+got.EndpointsLeftOut != 500 {
		t.Errorf("kept %d endpoints, left out %d", len(got.Endpoints), got.EndpointsLeftOut)
	}
}

func TestSave_FolderIsALink(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(dir, "feedback")); err != nil {
		t.Skip("cannot make a link here:", err)
	}
	if err := Save(dir, Record{Connector: "acme", Status: "ran"}); err == nil {
		t.Error("Save wrote through a linked folder")
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Errorf("the link target holds %v", entries)
	}
	if _, _, err := Load(dir, "acme"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load read through a linked folder: %v", err)
	}
}
