package owneronly_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/internal/owneronly"
	"github.com/trustabl/shadow-ai/internal/owneronly/owneronlytest"
)

func TestFolder_MakesItOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := owneronly.Folder(dir); err != nil {
		t.Fatal(err)
	}
	owneronlytest.Folder(t, dir)
}

func TestFile_MakesItOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := owneronly.File(f, path); err != nil {
		t.Fatal(err)
	}
	owneronlytest.File(t, path)
}

func TestFolder_MissingFolderIsNamed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	err := owneronly.Folder(dir)
	if err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("got %v, want an error naming %s", err, dir)
	}
}

func TestCheckFolder_PrivateFolderPasses(t *testing.T) {
	dir := t.TempDir()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := owneronly.CheckFolder(dir, info); err != nil {
		t.Errorf("CheckFolder(%s): %v", dir, err)
	}
}
