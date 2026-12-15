//go:build !darwin && !windows && !linux

package detect

import "errors"

// errUnsupported is returned where this system has no way to list apps or
// processes.
var errUnsupported = errors.New("detect: not supported on this system")

func listApps(home string) ([]string, error) { return nil, errUnsupported }
