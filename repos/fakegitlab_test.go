package repos

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGitLab is a small GitLab API for tests. It answers the group project
// list, the repository tree, the raw file route and the user route.
type fakeGitLab struct {
	// Groups maps a group path (such as acme or acme/platform) to the repos in
	// it. A repo's Project is a subgroup path under the group, or "". Its
	// path_with_namespace is group, then Project, then Name.
	Groups map[string][]fakeRepo
	// Tokens are the tokens the API accepts. Empty accepts any token.
	Tokens []string
	// PageSize is how many projects one list page holds. 0 means 100.
	PageSize int
	// TreePageSize is how many entries one tree page holds. 0 means 100.
	TreePageSize int
	// Remaining is the value of the RateLimit-Remaining header. 0 means 500.
	Remaining int

	clock *fakeClock
	mu    sync.Mutex
	calls []string
}

// newFakeGitLab makes a fake whose rate-limit reset is a minute after the
// clock.
func newFakeGitLab(t *testing.T, clock *fakeClock) *fakeGitLab {
	t.Helper()
	return &fakeGitLab{Groups: map[string][]fakeRepo{}, clock: clock}
}

// Calls returns every request seen so far, as the escaped path, then ? and the
// raw query when there is one.
func (f *fakeGitLab) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

type gitlabFakeProject struct {
	id       int64
	fullPath string
	repo     fakeRepo
}

// projects lists every project with a stable id, in group then list order.
func (f *fakeGitLab) projects() []gitlabFakeProject {
	groups := make([]string, 0, len(f.Groups))
	for g := range f.Groups {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	var out []gitlabFakeProject
	id := int64(1000)
	for _, g := range groups {
		for _, r := range f.Groups[g] {
			id++
			full := g
			if r.Project != "" {
				full += "/" + r.Project
			}
			full += "/" + r.Name
			out = append(out, gitlabFakeProject{id: id, fullPath: full, repo: r})
		}
	}
	return out
}

func gitlabFakeBranch(r fakeRepo) string {
	if r.Branch == "" {
		return "main"
	}
	return r.Branch
}

func (f *fakeGitLab) authorized(r *http.Request) bool {
	if len(f.Tokens) == 0 {
		return true
	}
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && slices.Contains(f.Tokens, tok)
}

func gitlabFakeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// page cuts items for the page in the query and sets X-Next-Page.
func gitlabFakePage[T any](w http.ResponseWriter, r *http.Request, size int, items []T) []T {
	if size <= 0 {
		size = 100
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	start := min((page-1)*size, len(items))
	end := min(start+size, len(items))
	if end < len(items) {
		w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
	} else {
		w.Header().Set("X-Next-Page", "")
	}
	return items[start:end]
}

// Handler is the fake API.
func (f *fakeGitLab) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		esc := r.URL.EscapedPath()
		line := esc
		if r.URL.RawQuery != "" {
			line += "?" + r.URL.RawQuery
		}
		f.mu.Lock()
		f.calls = append(f.calls, line)
		f.mu.Unlock()

		remaining := f.Remaining
		if remaining == 0 {
			remaining = 500
		}
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("RateLimit-Reset", strconv.FormatInt(f.clock.Now().Add(time.Minute).Unix(), 10))

		if !f.authorized(r) {
			gitlabFakeJSON(w, http.StatusUnauthorized, map[string]string{"message": "401 Unauthorized"})
			return
		}
		rest, ok := strings.CutPrefix(esc, "/api/v4/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		seg := strings.Split(rest, "/")
		switch {
		case len(seg) == 1 && seg[0] == "user":
			gitlabFakeJSON(w, http.StatusOK, map[string]string{"username": "dana"})
		case len(seg) == 3 && seg[0] == "groups" && seg[2] == "projects":
			f.listProjects(w, r, seg[1])
		case len(seg) == 4 && seg[0] == "projects" && seg[2] == "repository" && seg[3] == "tree":
			f.tree(w, r, seg[1])
		case len(seg) == 6 && seg[0] == "projects" && seg[2] == "repository" && seg[3] == "files" && seg[5] == "raw":
			f.file(w, r, seg[1], seg[4])
		default:
			http.NotFound(w, r)
		}
	})
}

func (f *fakeGitLab) listProjects(w http.ResponseWriter, r *http.Request, rawGroup string) {
	group, err := url.PathUnescape(rawGroup)
	if err != nil || r.URL.Query().Get("include_subgroups") != "true" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var recs []map[string]any
	for _, p := range f.projects() {
		if !strings.HasPrefix(p.fullPath, group+"/") {
			continue
		}
		r0 := p.repo
		size := r0.Size
		if size == 0 && !r0.Empty {
			size = 2048
		}
		path := p.fullPath
		if r0.FullName != "" {
			path = r0.FullName
		}
		rec := map[string]any{
			"id":                  p.id,
			"path_with_namespace": path,
			"archived":            r0.Archived,
			"empty_repo":          r0.Empty,
			"statistics":          map[string]any{"repository_size": size},
		}
		if !r0.Empty {
			rec["default_branch"] = gitlabFakeBranch(r0)
		}
		recs = append(recs, rec)
	}
	gitlabFakeJSON(w, http.StatusOK, gitlabFakePage(w, r, f.PageSize, recs))
}

func (f *fakeGitLab) find(rawID string) (gitlabFakeProject, bool) {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return gitlabFakeProject{}, false
	}
	for _, p := range f.projects() {
		if p.id == id {
			return p, true
		}
	}
	return gitlabFakeProject{}, false
}

func (f *fakeGitLab) tree(w http.ResponseWriter, r *http.Request, rawID string) {
	p, ok := f.find(rawID)
	if !ok || r.URL.Query().Get("ref") != gitlabFakeBranch(p.repo) || r.URL.Query().Get("recursive") != "true" {
		gitlabFakeJSON(w, http.StatusNotFound, map[string]string{"message": "404 Tree Not Found"})
		return
	}
	names := make([]string, 0, len(p.repo.Files))
	for n := range p.repo.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	var entries []map[string]string
	dirs := map[string]bool{}
	for _, n := range names {
		parts := strings.Split(n, "/")
		for i := 1; i < len(parts); i++ {
			d := strings.Join(parts[:i], "/")
			if !dirs[d] {
				dirs[d] = true
				entries = append(entries, map[string]string{"path": d, "type": "tree"})
			}
		}
		entries = append(entries, map[string]string{"path": n, "type": "blob"})
	}
	gitlabFakeJSON(w, http.StatusOK, gitlabFakePage(w, r, f.TreePageSize, entries))
}

func (f *fakeGitLab) file(w http.ResponseWriter, r *http.Request, rawID, rawPath string) {
	p, ok := f.find(rawID)
	name, err := url.PathUnescape(rawPath)
	if !ok || err != nil || r.URL.Query().Get("ref") != gitlabFakeBranch(p.repo) {
		gitlabFakeJSON(w, http.StatusNotFound, map[string]string{"message": "404 File Not Found"})
		return
	}
	body, ok := p.repo.Files[name]
	if !ok {
		gitlabFakeJSON(w, http.StatusNotFound, map[string]string{"message": "404 File Not Found"})
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(body))
}

// gitlabStatusHandler answers every request with one status.
func gitlabStatusHandler(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gitlabFakeJSON(w, status, map[string]string{"message": "refused"})
	})
}

// gitlabLoopHandler answers every list page with a next page that does not
// move forward.
func gitlabLoopHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Next-Page", "1")
		gitlabFakeJSON(w, http.StatusOK, []any{})
	})
}
