//go:build !windows

package winreg

// Open returns nil off Windows: there is no registry to read.
func Open() Reader { return nil }
