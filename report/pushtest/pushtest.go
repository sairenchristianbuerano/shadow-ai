// Package pushtest is a stand-in for the collector route of a Trustabl
// Console, for tests of a push. It answers as the Console does: it checks the
// collector token, reads the report with the schema's version 1 parser, keeps
// what it takes, and answers 200, 207 or 400 with the counts and the
// refusals, or 401, 403, 405, 412 or 413 with a message. Steps given to Script
// come first, so a test can make it busy, redirect or drop a connection.
package pushtest

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// Path is the route the Console serves a collector's report on.
const Path = "/api/collect/inventory/observations"

// MaxBody is the most of a request the Console reads, in bytes.
const MaxBody = 2 << 20

// Options sets up a Server.
type Options struct {
	// Tokens maps a collector's name to its token, as the Console's
	// INVENTORY_COLLECTOR_TOKENS does. None turns the route off, so every
	// report gets 412.
	Tokens map[string]string
	// Now is the clock reports are checked against. Nil is time.Now.
	Now func() time.Time
}

// Step is one scripted answer.
type Step struct {
	// Status is the status to answer with.
	Status int
	// RetryAfter, when set, is sent as the Retry-After header.
	RetryAfter string
	// Location, when set, is sent as the Location header.
	Location string
	// Drop closes the connection without an answer.
	Drop bool
	// Body, when set, is sent as it is in place of the default answer.
	Body string
}

// Request is one request the server got, and what it answered.
type Request struct {
	Method        string
	Path          string
	Authorization string
	ContentType   string
	UserAgent     string
	Body          []byte
	// Status is the answer's status, 0 for a dropped connection.
	Status int
}

// Server is the stand-in. Its methods are safe to call while it serves.
type Server struct {
	// URL is the server's address, with no path.
	URL string

	srv    *httptest.Server
	tokens map[string]string // token to collector
	now    func() time.Time

	mu       sync.Mutex
	script   []Step
	requests []Request
	rows     []schema.Observation
	seen     map[string]string // content hash to the last observed_at
	agents   map[string]bool   // fingerprints with an agent
}

// New starts a server that the test closes when it ends.
func New(t testing.TB, o Options) *Server {
	t.Helper()
	s := &Server{
		tokens: map[string]string{},
		now:    o.Now,
		seen:   map[string]string{},
		agents: map[string]bool{},
	}
	for collector, token := range o.Tokens {
		s.tokens[token] = collector
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	t.Cleanup(s.srv.Close)
	return s
}

// Script queues answers that the next requests get, in order, before the
// server answers as the Console again.
func (s *Server) Script(steps ...Step) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.script = append(s.script, steps...)
}

// Requests returns a copy of the requests so far, in the order they came.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Rows returns a copy of the observations the server keeps, in the order it
// first took them.
func (s *Server) Rows() []schema.Observation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.rows)
}

// refusal and answer are the Console's answer to a report it read.
type refusal struct {
	Index  int    `json:"index"`
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type answer struct {
	Stored        int       `json:"stored"`
	Updated       int       `json:"updated"`
	Duplicates    int       `json:"duplicates"`
	AgentsCreated int       `json:"agents_created"`
	Refused       []refusal `json:"refused"`
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	req := Request{
		Method:        r.Method,
		Path:          r.URL.Path,
		Authorization: r.Header.Get("Authorization"),
		ContentType:   r.Header.Get("Content-Type"),
		UserAgent:     r.Header.Get("User-Agent"),
	}
	status, body := s.handle(w, r, &req)
	req.Status = status
	// Keep the request before answering or dropping the connection, so a
	// client that has seen the outcome always finds the request in Requests.
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	if status == 0 {
		drop(w)
		return
	}
	if b, ok := body.(raw); ok {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, string(b))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// handle works out the answer. A status of 0 means the connection is to be
// dropped with no answer.
func (s *Server) handle(w http.ResponseWriter, r *http.Request, req *Request) (int, any) {
	if r.URL.Path != Path {
		return http.StatusNotFound, message("not found")
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		return http.StatusMethodNotAllowed, message("method not allowed")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	req.Body = body
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return http.StatusRequestEntityTooLarge, message("body too large")
		}
		return http.StatusBadRequest, message("could not read body")
	}
	if step, ok := s.nextStep(); ok {
		return s.scripted(w, step)
	}
	if len(s.tokens) == 0 {
		return http.StatusPreconditionFailed, message("the collector route is off: set INVENTORY_COLLECTOR_TOKENS to turn it on")
	}
	collector, ok := s.tokens[bearer(req.Authorization)]
	if !ok {
		return http.StatusUnauthorized, message("the collector token is not valid")
	}
	report, refused := schema.ParseReportV1(body, s.now())
	if report != nil && report.Collector != collector {
		return http.StatusForbidden, message("this token writes only as the collector " + collector)
	}
	a := s.keep(report, refused)
	switch {
	case len(a.Refused) == 0:
		return http.StatusOK, a
	case a.Stored+a.Updated+a.Duplicates == 0:
		return http.StatusBadRequest, a
	}
	return http.StatusMultiStatus, a
}

func (s *Server) nextStep() (Step, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.script) == 0 {
		return Step{}, false
	}
	step := s.script[0]
	s.script = s.script[1:]
	return step, true
}

func (s *Server) scripted(w http.ResponseWriter, step Step) (int, any) {
	if step.Drop {
		return 0, nil
	}
	if step.RetryAfter != "" {
		w.Header().Set("Retry-After", step.RetryAfter)
	}
	if step.Location != "" {
		w.Header().Set("Location", step.Location)
	}
	if step.Body != "" {
		return step.Status, raw(step.Body)
	}
	return step.Status, message(http.StatusText(step.Status))
}

// drop closes the connection without an answer.
func drop(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			_ = conn.Close()
			return
		}
	}
	panic(http.ErrAbortHandler)
}

// raw is an answer sent as it is.
type raw string

// keep stores what the report holds, as the Console does: a report whose
// every observation was refused, or that was refused whole, moves nothing.
func (s *Server) keep(report *schema.Report, refused []schema.Refusal) answer {
	a := answer{Refused: []refusal{}}
	for _, r := range refused {
		a.Refused = append(a.Refused, refusal{Index: r.Index, Field: r.Field, Reason: r.Reason})
	}
	if report == nil || (len(report.Observations) == 0 && len(refused) > 0) {
		return a
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range report.Observations {
		id := o.ContentSHA256()
		at, known := s.seen[id]
		switch {
		case !known:
			a.Stored++
			s.rows = append(s.rows, o)
			if o.Kind == schema.KindAgent && !s.agents[o.Fingerprint] {
				s.agents[o.Fingerprint] = true
				a.AgentsCreated++
			}
		case at != o.ObservedAt:
			a.Updated++
		default:
			a.Duplicates++
		}
		s.seen[id] = o.ObservedAt
	}
	return a
}

func message(text string) map[string]string { return map[string]string{"message": text} }

// bearer returns the token of an Authorization header, as the Console reads it.
func bearer(header string) string {
	const prefix = "bearer "
	if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return header[len(prefix):]
	}
	return ""
}
