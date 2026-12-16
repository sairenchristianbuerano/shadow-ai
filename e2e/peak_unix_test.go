//go:build linux || darwin

package e2e

import (
	"runtime"
	"syscall"
)

// peakSystemMemory is the most memory the system has given this process at
// once (its peak resident set), in bytes, or 0 when it cannot be read.
func peakSystemMemory() uint64 {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		return 0
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return uint64(u.Maxrss) // bytes on Apple systems
	}
	return uint64(u.Maxrss) * 1024 // kilobytes on Linux
}
