//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package detect

func elevated() bool { return false }
