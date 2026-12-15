//go:build windows

package detect

import (
	"errors"
	"io"
	"os"
	"syscall"
)

var (
	errNotRegular  = errors.New("detect: not a regular file")
	errTooLarge    = errors.New("detect: file is too large")
	errPlaceholder = errors.New("detect: file is a cloud placeholder or a link")
)

const (
	attrReparsePoint    = 0x400
	attrOffline         = 0x1000
	attrRecallOnOpen    = 0x40000
	attrRecallOnDataAcc = 0x400000
)

// readSmallFile reads a regular file of at most limit bytes. The file itself
// is never a link; folders on the way may be. It also refuses files that a
// read would download.
func readSmallFile(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errNotRegular
	}
	if d, ok := before.Sys().(*syscall.Win32FileAttributeData); ok {
		if d.FileAttributes&(attrReparsePoint|attrOffline|attrRecallOnOpen|attrRecallOnDataAcc) != 0 {
			return nil, errPlaceholder
		}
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
