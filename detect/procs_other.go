//go:build !darwin && !windows && !linux

package detect

func listProcesses() ([]string, error) { return nil, errUnsupported }
