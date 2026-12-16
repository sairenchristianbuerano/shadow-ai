package run

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// testGit runs git for test setup with no user or system config.
func testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Dana", "GIT_AUTHOR_EMAIL=dana@corp.test",
		"GIT_COMMITTER_NAME=Dana", "GIT_COMMITTER_EMAIL=dana@corp.test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newRepo makes a git repo on branch main, or skips when git is missing.
func newRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	testGit(t, dir, "init", "-q", "-b", "main")
	return dir
}

func put(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, dir, msg string) string {
	t.Helper()
	testGit(t, dir, "add", "-A")
	testGit(t, dir, "commit", "-q", "-m", msg)
	return testGit(t, dir, "rev-parse", "HEAD")
}

func TestResolveBase_FindsBranchAndCommit(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "a.py", "one")
	id := commit(t, dir, "one")
	for _, ref := range []string{"main", id} {
		got, err := ResolveBase(context.Background(), dir, ref)
		if err != nil || got != id || len(got) != 40 {
			t.Fatalf("ResolveBase(%q) = %q, %v, want %q", ref, got, err, id)
		}
	}
}

func TestResolveBase_Missing(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "a.py", "one")
	commit(t, dir, "one")
	if _, err := ResolveBase(context.Background(), dir, "origin/nope"); err == nil || !isMissing(err) {
		t.Fatalf("err = %v, want ErrBaseMissing", err)
	}
}

func isMissing(err error) bool { return err == ErrBaseMissing }

func TestResolveBase_RefusesOptions(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "a.py", "one")
	commit(t, dir, "one")
	marker := filepath.Join(t.TempDir(), "marker")
	for _, ref := range []string{"-x", "--upload-pack=x", "--output=" + marker, "a b", "a\nb", "a\x00b", ""} {
		_, err := ResolveBase(context.Background(), dir, ref)
		if err == nil || isMissing(err) {
			t.Errorf("ResolveBase(%q) err = %v, want a refusal", ref, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("an option reached git")
	}
}

func TestReadTree_WritesTheCommit(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "a.py", "one")
	put(t, dir, "src/b.py", "bee")
	first := commit(t, dir, "one")
	put(t, dir, "a.py", "two")
	commit(t, dir, "two")
	put(t, dir, "a.py", "three")
	before := testGit(t, dir, "status", "--porcelain")

	dst := t.TempDir()
	if err := ReadTree(context.Background(), dir, first, dst); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{"a.py": "one", "src/b.py": "bee"} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v, want %q", rel, got, err, want)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.py")); string(got) != "three" {
		t.Fatalf("the work tree's a.py = %q", got)
	}
	if after := testGit(t, dir, "status", "--porcelain"); after != before {
		t.Fatalf("status changed: %q to %q", before, after)
	}
}

func TestReadTree_SkipsLinksAndSubmodules(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "a.py", "one")
	put(t, dir, "target.txt", "secret")
	testGit(t, dir, "add", "-A")
	// A link and a submodule entry, made in the index so the test needs no
	// symlink support on this OS.
	linkID := hashOf(t, dir, "target.txt")
	testGit(t, dir, "update-index", "--add", "--cacheinfo", "120000,"+linkID+",link")
	testGit(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("a", 40)+",sub")
	testGit(t, dir, "commit", "-q", "-m", "links")
	id := testGit(t, dir, "rev-parse", "HEAD")

	dst := t.TempDir()
	if err := ReadTree(context.Background(), dir, id, dst); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dst)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "a.py,target.txt" {
		t.Fatalf("written = %v, want a.py and target.txt only", names)
	}
}

func hashOf(t *testing.T, dir, rel string) string {
	t.Helper()
	return testGit(t, dir, "hash-object", "-w", rel)
}

func TestReadTree_RefusesEscapingPaths(t *testing.T) {
	for _, p := range []string{"../x", "/abs", "a/../../x", "", ".git/config", "a/.GIT/hooks/x", `..\x`} {
		if safeTreePath(p) {
			t.Errorf("%q was accepted", p)
		}
	}
	if !safeTreePath("src/a.py") {
		t.Error("src/a.py was refused")
	}
	if runtime.GOOS == "windows" {
		for _, p := range []string{"C:x", "con", `a\..\..\x`, "nul.txt"} {
			if safeTreePath(p) {
				t.Errorf("%q was accepted on windows", p)
			}
		}
	}
}

func TestReadTree_NothingOutsideDst(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "a.py", "one")
	id := commit(t, dir, "one")
	parent := t.TempDir()
	dst := filepath.Join(parent, "dst")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ReadTree(context.Background(), dir, id, dst); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 1 {
		t.Fatalf("the parent folder holds %d entries", len(entries))
	}
}
