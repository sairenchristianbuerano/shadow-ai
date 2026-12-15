//go:build !((dragonfly && cgo) || (freebsd && cgo) || linux || netbsd || openbsd)

package detect

// defaultBus is always up where the keychain is not reached over D-Bus.
func defaultBus() (bool, string) { return true, "" }
