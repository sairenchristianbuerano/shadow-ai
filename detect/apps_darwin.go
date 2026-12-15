//go:build darwin

package detect

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const maxAppsPerFolder = 5000

// listApps names the .app folders in the application folders.
func listApps(home string) ([]string, error) {
	dirs := []string{"/Applications", "/Applications/Utilities"}
	if home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	var apps []string
	read := false
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		read = true
		n := 0
		for _, e := range entries {
			if n >= maxAppsPerFolder {
				break
			}
			if name, ok := strings.CutSuffix(e.Name(), ".app"); ok {
				apps = append(apps, name)
				n++
			}
		}
	}
	if !read {
		return nil, errors.New("detect: no application folder could be read")
	}
	return apps, nil
}
