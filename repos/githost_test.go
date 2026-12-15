package repos

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// gitRequest is one request the test host saw.
type gitRequest struct {
	Path          string
	Authorization string
	UserInfo      bool
}

// repoOpt changes a work repo after its files are staged and before the
// commit.
type repoOpt func(t *testing.T, work string)

// gitHost serves bare repos over loopback through git http-backend.
type gitHost struct {
	t    *testing.T
	root string
	srv  *httptest.Server

	// allowAuth, when set, decides from the Authorization header whether a
	// request may pass. A refused request gets 401.
	allowAuth func(authorization string) bool

	mu   sync.Mutex
	reqs []gitRequest
}

// requireGit skips the test when git or git-http-backend is missing.
func requireGit(t *testing.T) {
	t.Helper()
	// Loopback clones must never go through a proxy from the machine.
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(name, "")
	}
	for _, name := range []string{"NO_PROXY", "no_proxy"} {
		t.Setenv(name, "127.0.0.1,localhost")
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not on PATH")
	}
	out, err := exec.Command(gitPath, "--exec-path").Output()
	if err != nil {
		t.Skip("git --exec-path failed")
	}
	matches, _ := filepath.Glob(filepath.Join(strings.TrimSpace(string(out)), "git-http-backend*"))
	if len(matches) == 0 {
		t.Skip("git-http-backend is not installed")
	}
}

// gitIsolatedEnv is the environment for fixture git commands: nothing from
// the machine's git setup.
func gitIsolatedEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(kv), "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	)
}

// gitRun runs git with an isolated config and returns trimmed stdout.
func gitRun(t *testing.T, dir, stdin string, args ...string) string {
	t.Helper()
	full := append([]string{
		"-c", "user.name=Test",
		"-c", "user.email=dana@corp.test",
		"-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=main",
	}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	cmd.Env = gitIsolatedEnv()
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}

// testGit runs a git command with an isolated config in dir.
func testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return gitRun(t, dir, "", args...)
}

// newGitHost starts a host with no repos.
func newGitHost(t *testing.T) *gitHost {
	t.Helper()
	requireGit(t)
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not on PATH")
	}
	h := &gitHost{t: t, root: t.TempDir()}
	backend := &cgi.Handler{
		Path: gitPath,
		Args: []string{"http-backend"},
		Env: []string{
			"GIT_PROJECT_ROOT=" + h.root,
			"GIT_HTTP_EXPORT_ALL=1",
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=" + os.DevNull,
		},
	}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		h.mu.Lock()
		h.reqs = append(h.reqs, gitRequest{Path: r.URL.Path, Authorization: auth, UserInfo: r.URL.User != nil})
		allow := h.allowAuth
		h.mu.Unlock()
		if allow != nil && !allow(auth) {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

// URL is the host's base address, like http://127.0.0.1:port.
func (h *gitHost) URL() string { return h.srv.URL }

// requests returns a copy of the requests seen so far.
func (h *gitHost) requests() []gitRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]gitRequest(nil), h.reqs...)
}

// addRepo commits files into a work repo and serves a bare copy at urlPath
// (for example /acme/app.git).
func (h *gitHost) addRepo(urlPath string, files map[string]string, opts ...repoOpt) {
	t := h.t
	t.Helper()
	work := t.TempDir()
	gitRun(t, work, "", "init", "-q")
	for name, body := range files {
		full := filepath.Join(work, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, work, "", "add", "-A")
	for _, opt := range opts {
		opt(t, work)
	}
	gitRun(t, work, "", "commit", "-q", "--allow-empty", "-m", "init")
	dst := filepath.Join(h.root, filepath.FromSlash(urlPath))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, "", "", "clone", "-q", "--bare", work, dst)
}

// withSymlink adds a symbolic link entry pointing at target.
func withSymlink(path, target string) repoOpt {
	return func(t *testing.T, work string) {
		t.Helper()
		sha := gitRun(t, work, target, "hash-object", "-w", "--stdin")
		gitRun(t, work, "", "update-index", "--add", "--cacheinfo", "120000,"+sha+","+path)
	}
}

// withSubmodule adds a submodule entry whose url is url.
func withSubmodule(path, url string) repoOpt {
	return func(t *testing.T, work string) {
		t.Helper()
		mod := fmt.Sprintf("[submodule %q]\n\tpath = %s\n\turl = %s\n", path, path, url)
		if err := os.WriteFile(filepath.Join(work, ".gitmodules"), []byte(mod), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, work, "", "add", ".gitmodules")
		const commit = "1234567890abcdef1234567890abcdef12345678"
		gitRun(t, work, "", "update-index", "--add", "--cacheinfo", "160000,"+commit+","+path)
	}
}

// gitLFSPointer is the text a Git LFS pointer file holds.
const gitLFSPointer = "version https://git-lfs.github.com/spec/v1\n" +
	"oid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393\n" +
	"size 12345\n"

// withLFSPointer adds a file that holds a Git LFS pointer.
func withLFSPointer(path string) repoOpt {
	return func(t *testing.T, work string) {
		t.Helper()
		full := filepath.Join(work, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(gitLFSPointer), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, work, "", "add", path)
	}
}
