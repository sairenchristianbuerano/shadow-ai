package code

import (
	"fmt"
	"github.com/trustabl/shadow-ai/signatures"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// writeRepo creates files (slash paths) under a new temp dir and returns it.
func writeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// embeddedBundle returns the real signatures bundle or fails the test.
func embeddedBundle(t *testing.T) *signatures.Bundle {
	t.Helper()
	b, err := signatures.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// testCommit is one commit made by gitRepo.
type testCommit struct {
	Email string
	Date  string // RFC 3339; sets the author and committer dates
	Files map[string]string
}

// testGitEnv is the environment for git commands in test setup.
func testGitEnv(extra ...string) []string {
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	return append(env, extra...)
}

// runTestGit runs git in dir for test setup and fails the test on error.
func runTestGit(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=Test", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// gitRepo makes a repo with files in an initial state, an optional origin and
// the given commits. It skips the test when git is missing.
func gitRepo(t *testing.T, files map[string]string, origin string, commits []testCommit) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := writeRepo(t, files)
	runTestGit(t, root, testGitEnv(), "init", "-q")
	if origin != "" {
		runTestGit(t, root, testGitEnv(), "remote", "add", "origin", origin)
	}
	for i, c := range commits {
		for rel, content := range c.Files {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		env := testGitEnv("GIT_AUTHOR_DATE="+c.Date, "GIT_COMMITTER_DATE="+c.Date)
		runTestGit(t, root, env, "add", "-A")
		runTestGit(t, root, env, "-c", "user.email="+c.Email, "commit", "-q", "--allow-empty",
			"-m", fmt.Sprintf("c%d", i))
	}
	return root
}
