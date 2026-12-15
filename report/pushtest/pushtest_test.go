package pushtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testToken = "test-collector-token-not-a-real-secret-01"

var clock = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func newServer(t *testing.T) *Server {
	t.Helper()
	return New(t, Options{
		Tokens: map[string]string{"discover": testToken},
		Now:    func() time.Time { return clock },
	})
}

// observation is a version 1 agent observation that the schema takes, with
// an agent type that can be made unknown to have it refused.
func observation(n int, agentType string) string {
	return fmt.Sprintf(`{"agent_type":%q,"collector":"discover","confidence":90,`+
		`"evidence":{"kind":"npm_package","package":"@example/agent-%d","version":"1.0.0"},`+
		`"fingerprint":"process:example-agent-%d","kind":"agent","layer":2,"name":"Example agent %d",`+
		`"observed_at":"2026-12-15T08:00:00Z","person":"dana@corp.test","schema_version":"1","source":"device:dev-0142"}`,
		agentType, n, n, n)
}

func reportJSON(collector string, observations ...string) []byte {
	return fmt.Appendf(nil, `{"collector":%q,"observations":[%s],"reported_at":"2026-12-15T08:30:00Z","schema_version":"1"}`,
		collector, strings.Join(observations, ","))
}

func post(t *testing.T, s *Server, method, token string, body []byte) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+Path, bytes.NewReader(body))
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
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("answer is not JSON: %q", data)
	}
	return resp.StatusCode, out
}

func TestServer_AnswersAsTheConsole(t *testing.T) {
	good := reportJSON("discover", observation(1, "coding_agent"))
	cases := []struct {
		name   string
		tokens map[string]string
		method string
		token  string
		body   []byte
		want   int
	}{
		{"route off", map[string]string{}, http.MethodPost, testToken, good, http.StatusPreconditionFailed},
		{"no token", nil, http.MethodPost, "", good, http.StatusUnauthorized},
		{"wrong token", nil, http.MethodPost, "another-token-that-is-not-real-0000", good, http.StatusUnauthorized},
		{"another collector", nil, http.MethodPost, testToken, reportJSON("discover-endpoint", strings.ReplaceAll(observation(1, "coding_agent"), `"discover"`, `"discover-endpoint"`)), http.StatusForbidden},
		{"not a post", nil, http.MethodGet, testToken, nil, http.StatusMethodNotAllowed},
		{"too large", nil, http.MethodPost, testToken, bytes.Repeat([]byte(" "), MaxBody+1), http.StatusRequestEntityTooLarge},
		{"taken", nil, http.MethodPost, testToken, good, http.StatusOK},
		{"some refused", nil, http.MethodPost, testToken, reportJSON("discover", observation(1, "coding_agent"), observation(2, "robot")), http.StatusMultiStatus},
		{"all refused", nil, http.MethodPost, testToken, reportJSON("discover", observation(2, "robot")), http.StatusBadRequest},
		{"refused whole", nil, http.MethodPost, testToken, []byte(`{"schema_version":"2"}`), http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tokens := c.tokens
			if tokens == nil {
				tokens = map[string]string{"discover": testToken}
			}
			s := New(t, Options{Tokens: tokens, Now: func() time.Time { return clock }})
			got, _ := post(t, s, c.method, c.token, c.body)
			if got != c.want {
				t.Errorf("status %d, want %d", got, c.want)
			}
		})
	}
}

func TestServer_KeepsRowsAndCountsRepeats(t *testing.T) {
	s := newServer(t)
	body := reportJSON("discover", observation(1, "coding_agent"), observation(2, "robot"))
	status, a := post(t, s, http.MethodPost, testToken, body)
	if status != http.StatusMultiStatus || a["stored"] != 1.0 || a["agents_created"] != 1.0 {
		t.Fatalf("first answer %d %v", status, a)
	}
	refused := a["refused"].([]any)
	if len(refused) != 1 || refused[0].(map[string]any)["index"] != 1.0 || refused[0].(map[string]any)["field"] != "agent_type" {
		t.Fatalf("refused %v", refused)
	}
	status, a = post(t, s, http.MethodPost, testToken, reportJSON("discover", observation(1, "coding_agent")))
	if status != http.StatusOK || a["stored"] != 0.0 || a["duplicates"] != 1.0 {
		t.Fatalf("second answer %d %v", status, a)
	}
	rows := s.Rows()
	if len(rows) != 1 || rows[0].Fingerprint != "process:example-agent-1" {
		t.Fatalf("rows %+v", rows)
	}
}

func TestServer_AllRefusedMovesNothing(t *testing.T) {
	s := newServer(t)
	status, a := post(t, s, http.MethodPost, testToken, reportJSON("discover", observation(1, "robot")))
	if status != http.StatusBadRequest || a["stored"] != 0.0 {
		t.Fatalf("answer %d %v", status, a)
	}
	if len(s.Rows()) != 0 {
		t.Fatalf("rows %+v", s.Rows())
	}
}

func TestServer_ScriptComesFirst(t *testing.T) {
	s := newServer(t)
	s.Script(Step{Status: http.StatusServiceUnavailable, RetryAfter: "3"}, Step{Drop: true})
	req, _ := http.NewRequest(http.MethodPost, s.URL+Path, bytes.NewReader(reportJSON("discover")))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "3" {
		t.Fatalf("first answer %d %q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	req, _ = http.NewRequest(http.MethodPost, s.URL+Path, bytes.NewReader(reportJSON("discover")))
	if resp, err := http.DefaultClient.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("a dropped connection gave an answer")
	}
	if status, _ := post(t, s, http.MethodPost, testToken, reportJSON("discover")); status != http.StatusOK {
		t.Fatalf("after the script: %d", status)
	}
	got := s.Requests()
	if len(got) != 3 || got[0].Status != 503 || got[1].Status != 0 || got[2].Status != 200 {
		t.Fatalf("requests %+v", got)
	}
}
