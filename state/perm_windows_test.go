package state

import (
	"path/filepath"
	"testing"

	"github.com/trustabl/shadow-ai/internal/owneronly/owneronlytest"
)

func TestPerm_NewFolderIsOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	s, err := Open(dir)
	requireNoError(t, err)
	defer s.Close()
	requireNoError(t, s.Save())
	owneronlytest.Folder(t, dir)
	owneronlytest.File(t, filepath.Join(dir, stateName))
	owneronlytest.File(t, filepath.Join(dir, lockName))
}

func TestPerm_FilesInExistingFolderAreOwnerOnly(t *testing.T) {
	dir := t.TempDir() // keeps its inherited access list
	s, err := Open(dir)
	requireNoError(t, err)
	defer s.Close()
	requireNoError(t, s.Save())
	owneronlytest.File(t, filepath.Join(dir, stateName))
	owneronlytest.File(t, filepath.Join(dir, lockName))
}
