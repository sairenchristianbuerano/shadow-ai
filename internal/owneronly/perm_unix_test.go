//go:build !windows

package owneronly_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/internal/owneronly"
)

// folderWithMode makes a folder with mode m, whatever the umask.
func folderWithMode(t *testing.T, m os.FileMode) (string, os.FileInfo) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, m); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, info
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestCheckFolder_RefusesFolderOthersCanWrite(t *testing.T) {
	for _, m := range []os.FileMode{0o777, 0o770, 0o707, 0o720, 0o702} {
		dir, info := folderWithMode(t, m)
		err := owneronly.CheckFolder(dir, info)
		if err == nil || !strings.Contains(err.Error(), "other users can write to the folder "+dir) {
			t.Errorf("mode %o: got %v", m, err)
		}
		if got := modeOf(t, dir); got != m {
			t.Errorf("mode %o: changed to %o", m, got)
		}
	}
}

func TestCheckFolder_KeepsFolderOthersCannotWrite(t *testing.T) {
	for _, m := range []os.FileMode{0o700, 0o750, 0o755, 0o705} {
		dir, info := folderWithMode(t, m)
		if err := owneronly.CheckFolder(dir, info); err != nil {
			t.Errorf("mode %o: %v", m, err)
		}
		if got := modeOf(t, dir); got != m {
			t.Errorf("mode %o: changed to %o", m, got)
		}
	}
}
