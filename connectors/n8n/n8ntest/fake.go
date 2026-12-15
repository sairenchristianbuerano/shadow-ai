// Package n8ntest is a fake of the n8n public API the n8n connector reads,
// for tests and for a demo with no instance. Its sample is a recording: the workflow
// listing a real n8n 2.46.6 returned, in Docker, for three workflows made through its
// public API (testdata/workflows.json; the publisher's name replaced). It pages that
// listing by cursor and checks the API key, as n8n does.
package n8ntest

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
)

//go:embed testdata/workflows.json
var recorded []byte

// SampleAPIKey is the fake's key. It is not an n8n key.
const SampleAPIKey = "n8n-fake-api-key-for-tests-only"

// The sample's workflows and agent nodes, as the recording names them.
const (
	SampleExpenseWorkflow = "5za0ObaPnrWxIK3r"
	SampleSupportWorkflow = "TYRPlIieB4jyWnOS"
	SampleRefundWorkflow  = "miDv2LSkLQ8Q9zVj"
	SampleSupportAgent    = "9f1ee5dc-5f16-4e27-9eb8-d4860d9b4d5d"
	SampleSupervisor      = "0685113c-eea4-4222-ba09-7f8c5632dab1"
	SamplePolicyChecker   = "a8862c14-7156-424a-9257-fef39c57c65a"
)

// Fixture is what the fake instance holds.
type Fixture struct {
	APIKey string
	// Workflows are the workflow objects of GET /api/v1/workflows, as n8n writes them.
	Workflows []map[string]any
	// PageSize is the workflows per page; 0 means 2, so tests page.
	PageSize int
}

// Sample is the recording.
func Sample() Fixture {
	var page struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(recorded, &page); err != nil {
		panic("n8ntest: the recording is not JSON: " + err.Error())
	}
	return Fixture{APIKey: SampleAPIKey, Workflows: page.Data}
}

// Server is the fake.
type Server struct {
	*httptest.Server
	fixture Fixture

	mu sync.Mutex
	// Requests counts the listing's requests, for tests.
	Requests int
	// LastQuery is the last listing's query string, for tests.
	LastQuery string
}

// NewServer starts the fake.
func NewServer(f Fixture) *Server {
	s := newServer(f)
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Handler is the fake's handler, for a command that serves it on a port of its own.
func Handler(f Fixture) http.Handler { return http.HandlerFunc(newServer(f).serve) }

func newServer(f Fixture) *Server {
	if f.PageSize == 0 {
		f.PageSize = 2
	}
	return &Server{fixture: f}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/v1/workflows" || r.Method != http.MethodGet {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "not found"})
		return
	}
	if r.Header.Get("X-N8N-API-KEY") != s.fixture.APIKey {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Unauthorized"})
		return
	}
	s.mu.Lock()
	s.Requests++
	s.LastQuery = r.URL.RawQuery
	s.mu.Unlock()
	offset := 0
	if c := r.URL.Query().Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		n, convErr := strconv.Atoi(string(raw))
		if err != nil || convErr != nil || n < 0 || n > len(s.fixture.Workflows) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "An invalid cursor was provided"})
			return
		}
		offset = n
	}
	end := min(offset+s.fixture.PageSize, len(s.fixture.Workflows))
	body := map[string]any{"data": s.fixture.Workflows[offset:end], "nextCursor": nil}
	if end < len(s.fixture.Workflows) {
		body["nextCursor"] = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(end)))
	}
	writeJSON(w, http.StatusOK, body)
}
