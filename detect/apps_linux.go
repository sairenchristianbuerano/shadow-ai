//go:build linux

package detect

import (
	"os"
	"path/filepath"
	"strings"
)

const maxDesktopFiles = 2000

// listApps names the applications that have a .desktop file. A machine with
// none of the folders (a server) has no apps, which is not an error.
func listApps(home string) ([]string, error) {
	dirs := []string{
		"/usr/share/applications",
		"/usr/local/share/applications",
		"/var/lib/snapd/desktop/applications",
		"/var/lib/flatpak/exports/share/applications",
	}
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local/share/applications"),
			filepath.Join(home, ".local/share/flatpak/exports/share/applications"))
	}
	var apps []string
	files := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if files >= maxDesktopFiles {
				return apps, nil
			}
			if !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			files++
			data, err := readSmallFile(filepath.Join(dir, e.Name()), 64<<10)
			if err != nil {
				continue
			}
			if n := desktopName(data); n != "" {
				apps = append(apps, n)
			}
		}
	}
	return apps, nil
}
