package state

import (
	"os"
	"syscall"
	"unsafe"
)

// The standard library loads kernel32.dll from the system folder only.
var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

const (
	lockFailImmediately = 0x1
	lockExclusive       = 0x2
	errLockViolation    = syscall.Errno(33)
)

// tryLock takes an exclusive lock on the first byte of f without waiting. It
// returns ErrLocked when another handle holds it.
func tryLock(f *os.File) error {
	var ol syscall.Overlapped
	r, _, err := procLockFileEx.Call(f.Fd(), lockExclusive|lockFailImmediately, 0, 1, 0, uintptr(unsafe.Pointer(&ol)))
	if r != 0 {
		return nil
	}
	if err == errLockViolation {
		return ErrLocked
	}
	return err
}

func unlock(f *os.File) error {
	var ol syscall.Overlapped
	r, _, err := procUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&ol)))
	if r != 0 {
		return nil
	}
	return err
}
