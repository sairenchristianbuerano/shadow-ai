//go:build !windows

package owneronly

import (
	"fmt"
	"io/fs"
	"os"
)

// Folder makes a folder the tool made readable by its owner only.
func Folder(path string) error {
	if err := os.Chmod(path, 0o700); err != nil {
		return fmt.Errorf("cannot make %s private: %w", path, err)
	}
	return nil
}

// File makes a file the tool made readable by its owner only.
func File(f *os.File, path string) error {
	if err := f.Chmod(0o600); err != nil {
		return fmt.Errorf("cannot make %s private: %w", path, err)
	}
	return nil
}

// CheckFolder refuses a folder that already exists and that group or others
// can write to. Its mode is left as it is.
func CheckFolder(path string, info fs.FileInfo) error {
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("other users can write to the folder %s; make it private (chmod 700) or use another folder", path)
	}
	return nil
}
