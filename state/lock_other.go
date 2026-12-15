//go:build !windows && !(darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd)

package state

import (
	"errors"
	"os"
)

func tryLock(f *os.File) error {
	return errors.New("state: this system has no file lock for the state folder")
}

func unlock(f *os.File) error {
	return nil
}
