//go:build !windows

package report

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s: mode %o, want %o", path, got, want)
	}
}

func TestPerm_NewFolderIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if _, err := Write(sampleReport(), Options{Dir: dir, Now: fixedNow}); err != nil {
		t.Fatal(err)
	}
	checkMode(t, dir, 0o700)
	checkMode(t, filepath.Join(dir, FileJSON), 0o600)
	checkMode(t, filepath.Join(dir, FileSARIF), 0o600)
}

func TestPerm_ExistingFolderKeepsItsMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(sampleReport(), Options{Dir: dir, Now: fixedNow}); err != nil {
		t.Fatal(err)
	}
	checkMode(t, dir, 0o755)
	checkMode(t, filepath.Join(dir, FileJSON), 0o600)
	checkMode(t, filepath.Join(dir, FileSARIF), 0o600)
}

func TestPerm_ReplacedFileIsPrivate(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, FileJSON)
	if err := os.WriteFile(old, bytes.Repeat([]byte("x"), 1<<10), 0o644); err != nil {
		t.Fatal(err)
	}
	// WriteFile keeps the mode of an existing file, so set it on purpose.
	if err := os.Chmod(old, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(sampleReport(), Options{Dir: dir, Now: fixedNow}); err != nil {
		t.Fatal(err)
	}
	checkMode(t, old, 0o600)
}
