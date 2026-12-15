//go:build !windows

package owneronlytest

import (
	"os"
	"testing"
)

// Folder fails t unless path is a folder only its owner can use: mode 0700.
func Folder(t testing.TB, path string) {
	t.Helper()
	checkMode(t, path, 0o700)
}

// File fails t unless only its owner can read and write path: mode 0600.
func File(t testing.TB, path string) {
	t.Helper()
	checkMode(t, path, 0o600)
}

func checkMode(t testing.TB, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s: mode %o, want %o", path, got, want)
	}
}
