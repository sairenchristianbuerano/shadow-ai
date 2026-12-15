//go:build linux

package detect

import (
	"os"
	"path/filepath"
	"strings"
)

const maxProcesses = 100000

// listProcesses reads the name of each process from /proc.
func listProcesses() ([]string, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if len(names) >= maxProcesses {
			break
		}
		if !e.IsDir() || !isDigits(e.Name()) {
			continue
		}
		data, err := readSmallFile(filepath.Join("/proc", e.Name(), "comm"), 64)
		if err != nil {
			continue
		}
		if n := strings.TrimSpace(string(data)); n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
