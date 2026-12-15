//go:build unix && !darwin

package safefs

import "syscall"

// Only darwin has a placeholder flag on a file.
func dataless(st *syscall.Stat_t) bool { return false }
