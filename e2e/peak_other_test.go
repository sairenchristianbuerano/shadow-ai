//go:build !linux && !darwin && !windows

package e2e

// peakSystemMemory cannot be read on this system.
func peakSystemMemory() uint64 { return 0 }
