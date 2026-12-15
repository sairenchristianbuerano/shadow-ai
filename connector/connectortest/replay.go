package connectortest

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Exchange is one request the server knows and what it answers.
type Exchange struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	// Query is the raw query to match. Empty matches any query.
	Query  string            `json:"query,omitempty"`
	Status int               `json:"status"`
	Header map[string]string `json:"header,omitempty"`
	Body   json.RawMessage   `json:"body,omitempty"`
}

// Recording is what a replay server answers with.
type Recording struct {
	// Token, when set, is the bearer token a request must carry.
	Token     string     `json:"token,omitempty"`
	Exchanges []Exchange `json:"exchanges"`
}

// LoadRecording reads a recording from a JSON file.
func LoadRecording(fsys fs.FS, name string) (Recording, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Recording{}, err
	}
	var rec Recording
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return Recording{}, err
	}
	return rec, nil
}

// Server is a stand-in for a vendor's API.
//
// A request matches an exchange by method and path, and by raw query when the
// exchange sets one. The matching exchanges are served once each, in order,
// and then the last one repeats. {{base}} in a header or body is replaced
// with the server's URL.
type Server struct {
	*httptest.Server

	rec       Recording
	mu        sync.Mutex
	used      []bool
	requests  []string
	unmatched []string
}

// NewServer starts a server on the local machine. It closes with the test,
// and the test fails if a request matched nothing.
func NewServer(t testing.TB, rec Recording) *Server {
	t.Helper()
	s := &Server{rec: rec, used: make([]bool, len(rec.Exchanges))}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(func() {
		s.Server.Close()
		if got := s.Unmatched(); len(got) > 0 {
			t.Errorf("%d requests matched no recorded exchange: %s", len(got), strings.Join(got, ", "))
		}
	})
	return s
}

// Requests lists every request received, as METHOD /path?query.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

// Unmatched lists the requests no exchange matched.
func (s *Server) Unmatched() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.unmatched...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	line := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		line += "?" + r.URL.RawQuery
	}
	s.mu.Lock()
	s.requests = append(s.requests, line)
	s.mu.Unlock()

	if s.rec.Token != "" && r.Header.Get("Authorization") != "Bearer "+s.rec.Token {
		writeJSON(w, http.StatusUnauthorized, `{"error":"invalid_token"}`)
		return
	}
	ex, ok := s.pick(r)
	if !ok {
		s.mu.Lock()
		s.unmatched = append(s.unmatched, line)
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, `{"error":"no_recording"}`)
		return
	}
	base := s.URL
	for k, v := range ex.Header {
		w.Header().Set(k, strings.ReplaceAll(v, "{{base}}", base))
	}
	status := ex.Status
	if status == 0 {
		status = http.StatusOK
	}
	body := strings.ReplaceAll(string(ex.Body), "{{base}}", base)
	if w.Header().Get("Content-Type") == "" && body != "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// pick finds the first matching exchange not served yet, else the last
// matching one.
func (s *Server) pick(r *http.Request) (Exchange, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	last := -1
	for i, ex := range s.rec.Exchanges {
		if ex.Method != r.Method || ex.Path != r.URL.Path {
			continue
		}
		if ex.Query != "" && ex.Query != r.URL.RawQuery {
			continue
		}
		last = i
		if !s.used[i] {
			s.used[i] = true
			return ex, true
		}
	}
	if last < 0 {
		return Exchange{}, false
	}
	return s.rec.Exchanges[last], true
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
