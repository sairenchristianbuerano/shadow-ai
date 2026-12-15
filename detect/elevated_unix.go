//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package detect

import "os"

// elevated reports whether this process runs as root.
func elevated() bool { return os.Geteuid() == 0 }
