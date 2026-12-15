//go:build !windows

package report

import "os"

// restrictFolder makes a folder the tool made accessible to its user only.
func restrictFolder(path string) error {
	return os.Chmod(path, 0o700)
}

// restrictFile makes a file accessible to its user only.
func restrictFile(f *os.File, _ string) error {
	return f.Chmod(0o600)
}
