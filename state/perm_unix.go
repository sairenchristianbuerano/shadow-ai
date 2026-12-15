//go:build !windows

package state

import (
	"fmt"
	"io/fs"
	"os"
)

// restrictFolder makes a folder the tool made readable by its owner only.
func restrictFolder(path string) error {
	if err := os.Chmod(path, 0o700); err != nil {
		return fmt.Errorf("state: cannot make %s private: %w", path, err)
	}
	return nil
}

// restrictFile makes a file the tool made readable by its owner only.
func restrictFile(f *os.File, path string) error {
	if err := f.Chmod(0o600); err != nil {
		return fmt.Errorf("state: cannot make %s private: %w", path, err)
	}
	return nil
}

// checkFolder refuses a folder that already exists and that group or others
// can write to. Its mode is left as it is.
func checkFolder(path string, info fs.FileInfo) error {
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("state: other users can write to the folder %s; make it private (chmod 700) or use another folder", path)
	}
	return nil
}
