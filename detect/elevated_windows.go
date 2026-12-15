//go:build windows

package detect

import "golang.org/x/sys/windows"

// elevated reports whether this process runs elevated.
func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }
