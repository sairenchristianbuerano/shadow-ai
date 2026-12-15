//go:build unix

package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolve_Links(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "var", "home", "dana", "f"), nil)
	if err := os.Symlink("var/home", filepath.Join(root, "home")); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	r := newR(root, Limits{})
	if got, err := r.Resolve("/home"); err != nil || got != "/var/home" {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := r.Resolve("/out"); !errors.Is(err, ErrDenied) {
		t.Fatalf("target outside the root: %v", err)
	}
}
