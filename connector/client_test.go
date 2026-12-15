package connector

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// planted builds a token-shaped value at run time.
func planted() string { return "gh" + "p_" + strings.Repeat("a", 36) }

// plainClient is a client that may talk to an httptest server.
func plainClient(o ClientOptions) *Client {
	o.AllowPlainHTTP = true
	return NewClient(o)
}

func get(c *Client, rawURL string) (*Response, error) {
	return c.Do(context.Background(), func() (*Request, error) {
		return &Request{URL: rawURL, Template: "/x"}, nil
	})
}

func wantProblem(t *testing.T, err error, code string) *Problem {
	t.Helper()
	var p *Problem
	if !errors.As(err, &p) {
		t.Fatalf("want a problem with code %s, got %T", code, err)
	}
	if p.Code != code {
		t.Fatalf("problem code %q, want %q", p.Code, code)
	}
	return p
}

func TestClient_RefusesRedirects(t *testing.T) {
	var landed atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		landed.Add(1)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/landing", http.StatusFound)
		case "/away":
			http.Redirect(w, r, other.URL+"/landing", http.StatusFound)
		default:
			landed.Add(1)
		}
	}))
	defer srv.Close()
	c := plainClient(ClientOptions{})
	for _, path := range []string{"/same", "/away"} {
		resp, err := get(c, srv.URL+path)
		var ae *APIError
		if !errors.As(err, &ae) || ae.Status != 302 || ae.Code != "redirect_refused" {
			t.Fatalf("%s: got %v", path, err)
		}
		if resp == nil || resp.Status != 302 || resp.Header.Get("Location") == "" {
			t.Fatalf("%s: the response should come back with the error", path)
		}
		if p := ae.Problem(); p.Code != CodeProviderError {
			t.Fatalf("%s: problem %+v", path, p)
		}
	}
	if landed.Load() != 0 {
		t.Fatal("a redirect target was asked")
	}
}

func TestClient_ErrorsCarryNoBody(t *testing.T) {
	tok := planted()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"errorCode":"E0000006","errorSummary":"bodytext `+tok+`"}`)
	}))
	defer srv.Close()
	_, err := get(plainClient(ClientOptions{}), srv.URL+"/x")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 403 || ae.Code != "E0000006" {
		t.Fatalf("got %v", err)
	}
	for _, s := range []string{err.Error(), ae.Problem().Message, ProblemOf(err).Message} {
		if strings.Contains(s, tok) || strings.Contains(s, "bodytext") || strings.Contains(s, "errorSummary") {
			t.Fatalf("leak in %q", s)
		}
	}
}

func TestClient_RefusesABodyOverTheLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 2048)))
	}))
	defer srv.Close()
	c := plainClient(ClientOptions{MaxBody: 1024})
	_, err := get(c, srv.URL+"/x")
	wantProblem(t, err, CodeProviderError)
	// A request may raise its own limit.
	resp, err := c.Do(context.Background(), func() (*Request, error) {
		return &Request{URL: srv.URL + "/x", Template: "/x", MaxBody: 4096}, nil
	})
	if err != nil || len(resp.Body) != 2048 {
		t.Fatalf("got %v", err)
	}
}

func TestClient_RefusesPlainHTTP(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	_, err := get(NewClient(ClientOptions{}), srv.URL+"/x")
	p := wantProblem(t, err, CodeUnreachable)
	if strings.Contains(p.Message, srv.Listener.Addr().String()) {
		t.Fatal("the host is in the message")
	}
	// Any other scheme is refused even when plain HTTP is allowed.
	_, err = get(plainClient(ClientOptions{}), "ftp://files.corp.test/x")
	wantProblem(t, err, CodeUnreachable)
	if hits.Load() != 0 {
		t.Fatal("the server was asked")
	}
}

func TestClient_RefusesBadURLs(t *testing.T) {
	c := plainClient(ClientOptions{})
	for _, raw := range []string{"", "/relative", "http://[::1", "https:///nohost"} {
		_, err := get(c, raw)
		wantProblem(t, err, CodeUnreachable)
	}
}

func TestClient_RefusesUserInfo(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	pw := planted()
	u, _ := url.Parse(srv.URL)
	u.User = url.UserPassword("dana", pw)
	_, err := get(plainClient(ClientOptions{}), u.String()+"/x")
	p := wantProblem(t, err, CodeUnreachable)
	if strings.Contains(err.Error(), pw) || strings.Contains(p.Message, "dana") {
		t.Fatalf("leak in %q", p.Message)
	}
	if hits.Load() != 0 {
		t.Fatal("the server was asked")
	}
}

func TestClient_TransportErrorNamesNoURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := srv.Listener.Addr().String()
	target := srv.URL + "/x?token=" + planted()
	srv.Close()
	_, err := get(plainClient(ClientOptions{}), target)
	p := wantProblem(t, err, CodeUnreachable)
	if strings.Contains(err.Error(), "token") || strings.Contains(err.Error(), addr) {
		t.Fatalf("leak in %q", err.Error())
	}
	if p.Message == "" {
		t.Fatal("empty message")
	}
}

func TestClient_EndedContextReturnsItsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := plainClient(ClientOptions{}).Do(ctx, func() (*Request, error) {
		return &Request{URL: srv.URL + "/x"}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestClient_TimeoutNamesTheKind(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	_, err := get(plainClient(ClientOptions{Timeout: 50 * time.Millisecond}), srv.URL+"/x")
	p := wantProblem(t, err, CodeUnreachable)
	if p.Message != "the provider did not answer in time" {
		t.Fatalf("message %q", p.Message)
	}
}

func TestClient_WithRoots(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	plain := NewClient(ClientOptions{})
	_, err := get(plain, srv.URL+"/x")
	p := wantProblem(t, err, CodeUnreachable)
	if !strings.Contains(p.Message, "certificate is not trusted") {
		t.Fatalf("message %q", p.Message)
	}
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	if _, err := get(plain.WithRoots(roots), srv.URL+"/x"); err != nil {
		t.Fatalf("with roots: %v", err)
	}
}

func TestClient_WithDialer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	var dialed atomic.Int32
	real := func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialed.Add(1)
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}
	if _, err := get(plainClient(ClientOptions{}).WithDialer(real), srv.URL+"/x"); err != nil {
		t.Fatal(err)
	}
	if dialed.Load() == 0 {
		t.Fatal("the dialer was not used")
	}
	refuse := func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("refused for " + srv.URL)
	}
	_, err := get(plainClient(ClientOptions{}).WithDialer(refuse), srv.URL+"/x")
	p := wantProblem(t, err, CodeUnreachable)
	if strings.Contains(p.Message, "127.0.0.1") {
		t.Fatal("the address is in the message")
	}
}

func TestClient_SendsFormAndJSON(t *testing.T) {
	type seen struct{ method, ctype, accept, body string }
	got := make(chan seen, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- seen{r.Method, r.Header.Get("Content-Type"), r.Header.Get("Accept"), string(b)}
	}))
	defer srv.Close()
	c := plainClient(ClientOptions{})
	send := func(r Request) seen {
		r.URL = srv.URL + "/x"
		if _, err := c.Do(context.Background(), func() (*Request, error) { return &r, nil }); err != nil {
			t.Fatal(err)
		}
		return <-got
	}
	s := send(Request{Method: http.MethodPost, Form: url.Values{"a": {"b c"}}})
	if s.ctype != "application/x-www-form-urlencoded" || s.body != "a=b+c" || s.accept != "application/json" || s.method != "POST" {
		t.Fatalf("form: %+v", s)
	}
	s = send(Request{Method: http.MethodPut, JSON: []byte(`{"a":1}`), Header: http.Header{"Accept": {"text/plain"}}})
	if s.ctype != "application/json" || s.body != `{"a":1}` || s.accept != "text/plain" || s.method != "PUT" {
		t.Fatalf("json: %+v", s)
	}
	s = send(Request{})
	if s.method != "GET" || s.ctype != "" || s.accept != "application/json" {
		t.Fatalf("get: %+v", s)
	}
}

func TestClient_GetJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			_, _ = io.WriteString(w, `<html>`)
			return
		}
		_, _ = io.WriteString(w, `{"name":"acme"}`)
	}))
	defer srv.Close()
	c := plainClient(ClientOptions{})
	var out struct{ Name string }
	if _, err := c.GetJSON(context.Background(), Request{URL: srv.URL + "/ok", Template: "/ok"}, &out); err != nil || out.Name != "acme" {
		t.Fatalf("got %v %+v", err, out)
	}
	_, err := c.GetJSON(context.Background(), Request{URL: srv.URL + "/bad", Template: "/bad"}, &out)
	wantProblem(t, err, CodeProviderError)
}

func TestClient_BuildErrorIsReturned(t *testing.T) {
	want := errors.New("no signer")
	_, err := NewClient(ClientOptions{}).Do(context.Background(), func() (*Request, error) { return nil, want })
	if !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestResponse_JSON(t *testing.T) {
	var out struct{ A int }
	if err := (&Response{Body: []byte(`{"A":2}`)}).JSON(&out); err != nil || out.A != 2 {
		t.Fatalf("got %v %+v", err, out)
	}
	err := (&Response{Body: []byte(`{"A": nope`)}).JSON(&out)
	p := wantProblem(t, err, CodeProviderError)
	if p.Message != "the provider's answer was not the JSON its API documents" || strings.Contains(p.Message, "nope") {
		t.Fatalf("message %q", p.Message)
	}
}

func TestErrorCode(t *testing.T) {
	cases := map[string]string{
		`{"errorCode":"E0000011","errorSummary":"Invalid token"}`:              "E0000011",
		`{"error":"invalid_grant","error_description":"x"}`:                    "invalid_grant",
		`{"error":{"code":"InvalidAuthenticationToken","message":"x"}}`:        "InvalidAuthenticationToken",
		`{"error":{"errors":[{"reason":"accessNotConfigured"}],"status":"X"}}`: "accessNotConfigured",
		`{"error":{"status":"PERMISSION_DENIED","message":"x"}}`:               "PERMISSION_DENIED",
		`{"code":"resource_not_found","message":"x"}`:                          "resource_not_found",
		`[{"errorCode":"INVALID_SESSION_ID","message":"x"}]`:                   "INVALID_SESSION_ID",
		`{"error":"the token is bad for dana@corp.test"}`:                      "",
		`{"errorCode":"has space"}`:                                            "",
		`{"error":{"code":401}}`:                                               "",
		`<html>nope</html>`:                                                    "",
		``:                                                                     "",
	}
	for body, want := range cases {
		if got := errorCode([]byte(body)); got != want {
			t.Errorf("%s: got %q, want %q", body, got, want)
		}
	}
}

func TestMissingScope(t *testing.T) {
	if s := missingScope(`Bearer realm="x", scope="okta.logs.read", error="insufficient_scope"`); s != "okta.logs.read" {
		t.Errorf("scope %q", s)
	}
	if s := missingScope(`Bearer error="insufficient_scope", scope="bad<>"`); s != "a scope" {
		t.Errorf("scope %q", s)
	}
	if s := missingScope(`Bearer error="invalid_token"`); s != "" {
		t.Errorf("scope %q", s)
	}
}

func TestAPIError_Problem(t *testing.T) {
	cases := []struct {
		e    APIError
		code string
	}{
		{APIError{Status: 401}, CodeCredentialRefused},
		{APIError{Status: 403}, CodeMissingPermission},
		{APIError{Status: 403, Code: "userRateLimitExceeded"}, CodeRateLimited},
		{APIError{Status: 403, Code: "quotaExceeded"}, CodeRateLimited},
		{APIError{Status: 429}, CodeRateLimited},
		{APIError{Status: 301, Code: "redirect_refused"}, CodeProviderError},
		{APIError{Status: 404}, CodeProviderError},
		{APIError{Status: 409, Code: "conflict"}, CodeProviderError},
		{APIError{Status: 500}, CodeProviderError},
		{APIError{Status: 502}, CodeProviderError},
		{APIError{Status: 503}, CodeProviderError},
		{APIError{Status: 504}, CodeProviderError},
	}
	for _, tc := range cases {
		p := tc.e.Problem()
		if p.Code != tc.code || !IsProblemCode(p.Code) {
			t.Errorf("status %d code %q: got %+v, want %s", tc.e.Status, tc.e.Code, p, tc.code)
		}
	}
	if m := (&APIError{Status: 301}).Problem().Message; m != "the provider answered with a redirect, which is not followed" {
		t.Errorf("redirect message %q", m)
	}
}

func TestAPIError_Error(t *testing.T) {
	cases := []struct {
		e    APIError
		want string
	}{
		{APIError{Method: "GET", Template: "/a/{id}", Status: 500}, "GET /a/{id}: the provider answered 500"},
		{APIError{Method: "GET", Template: "/a", Status: 403, Code: "E1"}, "GET /a: the provider answered 403 (E1)"},
		{APIError{Method: "GET", Template: "/a", Status: 403, Scope: "s.read"}, "GET /a: the provider answered 403 (needs s.read)"},
		{APIError{Method: "POST", Template: "/a", Status: 403, Code: "E1", Scope: "s.read"}, "POST /a: the provider answered 403 (E1, needs s.read)"},
	}
	for _, tc := range cases {
		if got := tc.e.Error(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestStatusHelpers(t *testing.T) {
	err := error(&APIError{Status: 404, Code: "E1"})
	if !IsStatus(err, 403, 404) || IsStatus(err, 500) || IsStatus(errors.New("x"), 404) {
		t.Error("IsStatus")
	}
	if CodeOf(err) != "E1" || CodeOf(errors.New("x")) != "" {
		t.Error("CodeOf")
	}
	if SafeCode("E0000011") != "E0000011" || SafeCode("has a space") != "" || SafeCode("") != "" {
		t.Error("SafeCode")
	}
	for host, want := range map[string]bool{"127.0.0.1": true, "10.1.2.3": true, "169.254.169.254": true, "[::1]": true, "0.0.0.0": true, "8.8.8.8": false, "corp.test": false} {
		if PrivateAddress(host) != want {
			t.Errorf("PrivateAddress(%s) want %v", host, want)
		}
	}
}

func TestBaseURL(t *testing.T) {
	strict := NewClient(ClientOptions{})
	if _, err := strict.BaseURL("http://api.corp.test"); err == nil {
		t.Error("plain http should be refused")
	}
	u, err := strict.BaseURL(" https://api.corp.test/base/ ")
	if err != nil || u.String() != "https://api.corp.test/base" {
		t.Fatalf("got %v %v", u, err)
	}
	pw := planted()
	for _, bad := range []string{"https://dana:" + pw + "@api.corp.test", "https://api.corp.test/?token=x", "https://api.corp.test/#x", "/relative", "ftp://api.corp.test"} {
		_, err := strict.BaseURL(bad)
		if err == nil {
			t.Errorf("%s should be refused", bad)
			continue
		}
		if strings.Contains(err.Error(), pw) || strings.Contains(err.Error(), "corp.test") {
			t.Errorf("leak in %q", err.Error())
		}
	}
	if _, err := plainClient(ClientOptions{}).BaseURL("http://fake.corp.test:8080"); err != nil {
		t.Error(err)
	}
}

func TestSameOrigin(t *testing.T) {
	for next, want := range map[string]bool{
		"https://a.corp.test/api/v1/logs?after=2":     true,
		"https://A.CORP.TEST/api/v1/apps":             true,
		"https://evil.test/api/v1/logs":               false,
		"http://a.corp.test/api/v1/logs":              false,
		"https://dana:pw@a.corp.test/api/v1/logs":     false,
		"https://a.corp.test.evil.test/api/v1/logs":   false,
		"https://a.corp.test:8443/api/v1/logs?a=b":    false,
		"https://a.corp.test/api/v1/logs?b=https://x": true,
		"%zz": false,
	} {
		if SameOrigin("https://a.corp.test", next) != want {
			t.Errorf("%s: want %v", next, want)
		}
	}
	if SameOrigin("%zz", "https://a.corp.test") {
		t.Error("a bad base is never the same origin")
	}
}

func TestNextLink(t *testing.T) {
	h := http.Header{}
	h.Add("Link", `<https://a.corp.test/api/v1/logs?after=1>; rel="self"`)
	h.Add("Link", `<https://a.corp.test/api/v1/logs?after=2>; rel="next"`)
	if got := NextLink(h); got != "https://a.corp.test/api/v1/logs?after=2" {
		t.Errorf("next %q", got)
	}
	both := http.Header{"Link": {`<https://a.corp.test/p1>; rel="self", <https://a.corp.test/p2>; rel="next"`}}
	if got := NextLink(both); got != "https://a.corp.test/p2" {
		t.Errorf("next %q", got)
	}
	if NextLink(http.Header{}) != "" {
		t.Error("no link should give an empty string")
	}
}

func TestTemplateOf(t *testing.T) {
	cases := []struct{ template, raw, want string }{
		{"/api/v1/apps/{id}", "https://h.corp.test/api/v1/apps/0oa1", "/api/v1/apps/{id}"},
		{"/v1.0/users/{id}:x/@y", "https://h.corp.test/z", "/v1.0/users/{id}:x/@y"},
		{"", "https://h.corp.test/api/v1/apps/0oa1?after=SECRET", "/{}/{}/{}/{}"},
		{"", "/x?y=1", "/{}"},
		{"", "https://h.corp.test", "/"},
		{"no-slash", "https://h.corp.test/a/b", "/{}/{}"},
		{"/has space/{id}", "https://h.corp.test/a", "/{}"},
		{"/api?token=SECRET", "https://h.corp.test/a/b", "/{}/{}"},
		{"", "%zz", "/"},
	}
	for _, tc := range cases {
		got := templateOf(tc.template, tc.raw)
		if got != tc.want {
			t.Errorf("templateOf(%q, %q) = %q, want %q", tc.template, tc.raw, got, tc.want)
		}
		if strings.Contains(got, "SECRET") {
			t.Errorf("leak in %q", got)
		}
	}
}
