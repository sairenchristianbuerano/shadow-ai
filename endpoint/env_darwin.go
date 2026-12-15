//go:build darwin

package endpoint

import (
	"fmt"
	"os"
	"syscall"
)

// LocalEnv describes this machine.
func LocalEnv() (Env, error) {
	e, err := baseEnv()
	if err != nil {
		return Env{}, err
	}
	e.Elevated = os.Geteuid() == 0
	e.Processes = darwinProcesses
	return e, nil
}

// darwinProcesses lists process names from kern.proc.all. Paths need cgo, so
// they stay empty.
func darwinProcesses() ([]Process, error) {
	s, err := syscall.Sysctl("kern.proc.all")
	if err != nil {
		return nil, err
	}
	buf := []byte(s)
	// Sysctl drops one trailing NUL byte; a record that ends in zeros comes
	// back one short.
	if len(buf)%kinfoSize == kinfoSize-1 {
		buf = append(buf, 0)
	}
	if len(buf)%kinfoSize != 0 {
		return nil, fmt.Errorf("kern.proc.all: unexpected length %d", len(buf))
	}
	return kinfoProcs(buf), nil
}
