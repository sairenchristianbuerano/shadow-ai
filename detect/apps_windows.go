//go:build windows

package detect

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	uninstallKey     = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	maxUninstallKeys = 5000
)

// listApps reads the display names of installed programs from the uninstall
// keys.
func listApps(home string) ([]string, error) {
	places := []struct {
		root registry.Key
		view uint32
	}{
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
		{registry.CURRENT_USER, 0},
	}
	var apps []string
	read := false
	for _, p := range places {
		k, err := registry.OpenKey(p.root, uninstallKey, registry.ENUMERATE_SUB_KEYS|registry.READ|p.view)
		if err != nil {
			continue
		}
		read = true
		names, err := k.ReadSubKeyNames(maxUninstallKeys)
		if err == nil || len(names) > 0 {
			for _, n := range names {
				sub, err := registry.OpenKey(k, n, registry.QUERY_VALUE|p.view)
				if err != nil {
					continue
				}
				if v, _, err := sub.GetStringValue("DisplayName"); err == nil && v != "" {
					apps = append(apps, v)
				}
				sub.Close()
			}
		}
		k.Close()
	}
	if !read {
		return nil, errors.New("detect: no uninstall list could be read")
	}
	return apps, nil
}
