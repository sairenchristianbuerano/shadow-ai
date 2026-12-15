package detect

import "strings"

// desktopName is the Name= of the [Desktop Entry] group of a .desktop file.
// Translated names (Name[fr]=) and other groups are ignored.
func desktopName(data []byte) string {
	inEntry := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "Name" {
			return strings.TrimSpace(val)
		}
	}
	return ""
}
