//go:build !windows

package feedback

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSave_OwnerOnly(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Record{Connector: "acme", Status: "ran"}); err != nil {
		t.Fatal(err)
	}
	folder, err := os.Stat(filepath.Join(dir, "feedback"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := folder.Mode().Perm(); perm != 0o700 {
		t.Errorf("folder mode %o, want 700", perm)
	}
	file, err := os.Stat(filepath.Join(dir, "feedback", "acme.json"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := file.Mode().Perm(); perm != 0o600 {
		t.Errorf("file mode %o, want 600", perm)
	}
}

func TestLoad_RefusesALinkedRecord(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, []byte(`{"connector":"acme"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "feedback"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "feedback", "acme.json")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Load(dir, "acme"); err == nil || ok {
		t.Errorf("a linked record was read: %v %v", ok, err)
	}
}
