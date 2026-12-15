// Package slacktest is a stand-in Slack organization for the Slack connector's
// tests, and holds the golden sets another copy of the connector runs.
package slacktest

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Fake is a stand-in Slack organization: admin.apps.approved.list on the Web
// API and the Audit Logs API's log, as Slack documents them, with their
// refusals for a workspace that is not on the Enterprise plan. Both are served
// from the root, so a test points the connector's two endpoints at one server.
// Set its fields before the first request.
type Fake struct {
	// Token is the bearer token the server accepts.
	Token string
	// Enterprise says whether the organization is on the Enterprise plan.
	// Below it, both APIs answer feature_not_enabled.
	Enterprise bool
	// NoAuditScope refuses the audit log as a token without auditlogs:read.
	NoAuditScope bool
	// ApprovedError, when set, is the code admin.apps.approved.list refuses
	// with.
	ApprovedError string
	ApprovedApps  []map[string]any
	// Entries are audit log entries, in any order; the API serves them newest
	// first.
	Entries []map[string]any
	// PageSize, when set, caps a page, so a test can make a listing page.
	PageSize int

	mu       sync.Mutex
	requests []string
}

// Handler serves the organization.
func (s *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin.apps.approved.list", s.approved)
	mux.HandleFunc("GET /logs", s.logs)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		mux.ServeHTTP(w, r)
	})
}

// Requests lists the requests served, as METHOD /path.
func (s *Fake) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// SetEnterprise moves the organization onto the Enterprise plan or off it.
func (s *Fake) SetEnterprise(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Enterprise = v
}

// AddEntry adds an audit log entry.
func (s *Fake) AddEntry(e map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Entries = append(s.Entries, e)
}

// Empty removes every approved app and every audit log entry, so each listing
// comes back empty.
func (s *Fake) Empty() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ApprovedApps, s.Entries = nil, nil
}

func (s *Fake) enterprise() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Enterprise
}

func slackJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Fake) authed(w http.ResponseWriter, r *http.Request, audit bool) bool {
	if r.Header.Get("Authorization") != "Bearer "+s.Token {
		code := "invalid_auth"
		if audit {
			code = "invalid_authentication"
		}
		slackJSON(w, map[string]any{"ok": false, "error": code})
		return false
	}
	return true
}

// page returns the bounds of the page a request asks for and the cursor of the
// next one.
func (s *Fake) page(r *http.Request, n int) (int, int, string) {
	size := 100
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		size = v
	}
	if s.PageSize > 0 && s.PageSize < size {
		size = s.PageSize
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
	start, end := min(start, n), min(start+size, n)
	next := ""
	if end < n {
		next = strconv.Itoa(end)
	}
	return start, end, next
}

func (s *Fake) approved(w http.ResponseWriter, r *http.Request) {
	if !s.authed(w, r, false) {
		return
	}
	if !s.enterprise() {
		slackJSON(w, map[string]any{"ok": false, "error": "feature_not_enabled"})
		return
	}
	if s.ApprovedError != "" {
		slackJSON(w, map[string]any{"ok": false, "error": s.ApprovedError})
		return
	}
	s.mu.Lock()
	apps := slices.Clone(s.ApprovedApps)
	s.mu.Unlock()
	if apps == nil {
		apps = []map[string]any{}
	}
	start, end, next := s.page(r, len(apps))
	slackJSON(w, map[string]any{"ok": true, "approved_apps": apps[start:end], "response_metadata": map[string]any{"next_cursor": next}})
}

// logs serves the audit log, newest first, from oldest on, for the actions
// asked.
func (s *Fake) logs(w http.ResponseWriter, r *http.Request) {
	if !s.authed(w, r, true) {
		return
	}
	if !s.enterprise() {
		slackJSON(w, map[string]any{"ok": false, "error": "feature_not_enabled"})
		return
	}
	if s.NoAuditScope {
		slackJSON(w, map[string]any{"ok": false, "error": "missing_scope"})
		return
	}
	oldest, _ := strconv.ParseInt(r.URL.Query().Get("oldest"), 10, 64)
	asked := r.URL.Query().Get("action")
	actions := strings.Split(asked, ",")
	s.mu.Lock()
	all := slices.Clone(s.Entries)
	s.mu.Unlock()
	items := []map[string]any{}
	for _, e := range all {
		if int64(e["date_create"].(int)) >= oldest && (asked == "" || slices.Contains(actions, e["action"].(string))) {
			items = append(items, e)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i]["date_create"].(int) > items[j]["date_create"].(int) })
	start, end, next := s.page(r, len(items))
	slackJSON(w, map[string]any{"entries": items[start:end], "response_metadata": map[string]any{"next_cursor": next}})
}
