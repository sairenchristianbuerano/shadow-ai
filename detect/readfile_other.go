//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package detect

import (
	"errors"
	"io"
	"os"
)

var (
	errNotRegular = errors.New("detect: not a regular file")
	errTooLarge   = errors.New("detect: file is too large")
)

// readSmallFile reads a regular file of at most limit bytes. The file must
// not be a link when it is checked; on this platform a link swapped in after
// that check is not caught.
func readSmallFile(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, errNotRegular
	}
	if after.Size() > limit {
		return nil, errTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errTooLarge
	}
	return data, nil
}
