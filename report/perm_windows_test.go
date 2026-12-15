package report

import (
	"path/filepath"
	"testing"

	"github.com/trustabl/shadow-ai/internal/owneronly/owneronlytest"
)

func TestPerm_NewFolderIsOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if _, err := Write(sampleReport(), Options{Dir: dir, Now: fixedNow}); err != nil {
		t.Fatal(err)
	}
	owneronlytest.Folder(t, dir)
	owneronlytest.File(t, filepath.Join(dir, FileJSON))
	owneronlytest.File(t, filepath.Join(dir, FileSARIF))
}

func TestPerm_FilesInExistingFolderAreOwnerOnly(t *testing.T) {
	dir := t.TempDir() // keeps its inherited access list
	if _, err := Write(sampleReport(), Options{Dir: dir, Now: fixedNow}); err != nil {
		t.Fatal(err)
	}
	owneronlytest.File(t, filepath.Join(dir, FileJSON))
	owneronlytest.File(t, filepath.Join(dir, FileSARIF))
}
