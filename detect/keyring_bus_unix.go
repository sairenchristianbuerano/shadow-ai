//go:build (dragonfly && cgo) || (freebsd && cgo) || linux || netbsd || openbsd

package detect

import (
	"errors"
	"io/fs"
	"os"
)

// defaultBus checks for a D-Bus session on the systems where the keychain
// talks D-Bus.
func defaultBus() (bool, string) {
	exists := func(p string) bool {
		_, err := os.Stat(p)
		return err == nil || !errors.Is(err, fs.ErrNotExist)
	}
	return sessionBus(os.LookupEnv, exists, os.Getuid())
}
