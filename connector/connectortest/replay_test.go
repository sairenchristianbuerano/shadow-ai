package connectortest

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func get(t *testing.T, url, token string) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func TestServer_ServesInOrderThenRepeatsTheLast(t *testing.T) {
	srv := NewServer(t, Recording{Exchanges: []Exchange{
		{Method: "GET", Path: "/a", Status: 200, Body: []byte(`"one"`)},
		{Method: "GET", Path: "/a", Status: 200, Body: []byte(`"two"`)},
		{Method: "GET", Path: "/b", Status: 201, Body: []byte(`"other"`)},
	}})
	for _, want := range []string{`"one"`, `"two"`, `"two"`, `"two"`} {
		if _, body, _ := get(t, srv.URL+"/a", ""); body != want {
			t.Fatalf("got %s, want %s", body, want)
		}
	}
	if code, body, _ := get(t, srv.URL+"/b", ""); code != 201 || body != `"other"` {
		t.Fatalf("got %d %s", code, body)
	}
	if got := srv.Requests(); len(got) != 5 || got[0] != "GET /a" {
		t.Fatalf("requests = %v", got)
	}
	if len(srv.Unmatched()) != 0 {
		t.Fatalf("unmatched = %v", srv.Unmatched())
	}
}

func TestServer_MatchesTheQueryWhenSet(t *testing.T) {
	srv := NewServer(t, Recording{Exchanges: []Exchange{
		{Method: "GET", Path: "/a", Query: "page=2", Status: 200, Body: []byte(`"two"`)},
	}})
	if _, body, _ := get(t, srv.URL+"/a?page=2", ""); body != `"two"` {
		t.Fatalf("got %s", body)
	}
	if got := srv.Requests(); got[0] != "GET /a?page=2" {
		t.Fatalf("requests = %v", got)
	}
}

func TestServer_ReplacesBase(t *testing.T) {
	srv := NewServer(t, Recording{Exchanges: []Exchange{{
		Method: "GET", Path: "/a", Status: 200,
		Header: map[string]string{"Link": "<{{base}}/a?after=1>; rel=\"next\""},
		Body:   []byte(`{"self":"{{base}}/a"}`),
	}}})
	_, body, h := get(t, srv.URL+"/a", "")
	if !strings.Contains(body, srv.URL+"/a") || strings.Contains(body, "{{base}}") {
		t.Fatalf("body = %s", body)
	}
	if h.Get("Link") != "<"+srv.URL+"/a?after=1>; rel=\"next\"" {
		t.Fatalf("link = %s", h.Get("Link"))
	}
}

func TestServer_ChecksTheToken(t *testing.T) {
	srv := NewServer(t, Recording{Token: "t0ken", Exchanges: []Exchange{
		{Method: "GET", Path: "/a", Status: 200, Body: []byte(`"ok"`)},
	}})
	if code, body, _ := get(t, srv.URL+"/a", ""); code != 401 || body != `{"error":"invalid_token"}` {
		t.Fatalf("no token: %d %s", code, body)
	}
	if code, _, _ := get(t, srv.URL+"/a", "wrong"); code != 401 {
		t.Fatalf("wrong token: %d", code)
	}
	if code, body, _ := get(t, srv.URL+"/a", "t0ken"); code != 200 || body != `"ok"` {
		t.Fatalf("right token: %d %s", code, body)
	}
}

// failRecorder lets a test see what NewServer's cleanup would report.
type failRecorder struct {
	testing.TB
	cleanups []func()
	errors   []string
}

func (f *failRecorder) Helper()          {}
func (f *failRecorder) Cleanup(c func()) { f.cleanups = append(f.cleanups, c) }
func (f *failRecorder) Errorf(format string, args ...any) {
	f.errors = append(f.errors, format)
}

func TestServer_RecordsUnmatched(t *testing.T) {
	rec := &failRecorder{TB: t}
	srv := NewServer(rec, Recording{Exchanges: []Exchange{
		{Method: "GET", Path: "/a", Status: 200, Body: []byte(`"ok"`)},
	}})
	code, body, _ := get(t, srv.URL+"/missing?x=1", "")
	if code != 404 || body != `{"error":"no_recording"}` {
		t.Fatalf("got %d %s", code, body)
	}
	if got := srv.Unmatched(); len(got) != 1 || got[0] != "GET /missing?x=1" {
		t.Fatalf("unmatched = %v", got)
	}
	for i := len(rec.cleanups) - 1; i >= 0; i-- {
		rec.cleanups[i]()
	}
	if len(rec.errors) != 1 {
		t.Fatalf("cleanup reported %d errors, want 1", len(rec.errors))
	}
}

func TestLoadRecording(t *testing.T) {
	rec, err := LoadRecording(os.DirFS("testdata"), "acme-agents.json")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Token == "" || len(rec.Exchanges) != 2 {
		t.Fatalf("recording = %+v", rec)
	}
	if rec.Exchanges[1].Query != "after=agt-2" {
		t.Fatalf("query = %q", rec.Exchanges[1].Query)
	}
	if _, err := LoadRecording(os.DirFS("testdata"), "nope.json"); err == nil {
		t.Fatal("a missing file must fail")
	}
}

func TestServer_ServesTheAcmeRecording(t *testing.T) {
	rec, err := LoadRecording(os.DirFS("testdata"), "acme-agents.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(t, rec)
	code, body, h := get(t, srv.URL+"/api/v1/agents", rec.Token)
	if code != 200 || !strings.Contains(body, "agt-1") || !strings.Contains(h.Get("Link"), srv.URL+"/api/v1/agents?after=agt-2") {
		t.Fatalf("page 1: %d %s %v", code, body, h)
	}
	code, body, h = get(t, srv.URL+"/api/v1/agents?after=agt-2", rec.Token)
	if code != 200 || !strings.Contains(body, "agt-4") || h.Get("Link") != "" {
		t.Fatalf("page 2: %d %s %v", code, body, h)
	}
}
