//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package detect

import (
	"errors"
	"io"
	"os"
	"syscall"
)

var (
	errNotRegular = errors.New("detect: not a regular file")
	errTooLarge   = errors.New("detect: file is too large")
)

// readSmallFile reads a regular file of at most limit bytes. The file itself
// is never a link; folders on the way may be. It never blocks on a pipe or
// device.
func readSmallFile(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readOpened(f, before, limit)
}

func readOpened(f *os.File, before os.FileInfo, limit int64) ([]byte, error) {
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
