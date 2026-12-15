//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package detect

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestReadSmallFile_NamedPipe(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip("cannot make a pipe here")
	}
	done := make(chan error, 1)
	go func() {
		_, err := readSmallFile(p, 8)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errNotRegular) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("read blocked on a named pipe")
	}
}
