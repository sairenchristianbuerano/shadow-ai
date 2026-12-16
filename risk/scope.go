package risk

import (
	"slices"
	"strings"
)

const googleAuth = "https://www.googleapis.com/auth/"

// PrivilegedScope reports whether one OAuth scope lets an agent write or
// administer: a write or admin scope, or an API's full access. An admin API
// scope counts even when it only reads.
func PrivilegedScope(scope string) bool {
	s := strings.ToLower(strings.TrimSpace(scope))
	if s == "" {
		return false
	}
	if s == "https://mail.google.com" || s == "https://mail.google.com/" {
		return true
	}
	if rest, ok := strings.CutPrefix(s, googleAuth); ok {
		// A Google scope with no dot is the whole API.
		if !strings.Contains(rest, ".") {
			return true
		}
		s = rest
	} else if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if strings.Contains(strings.Join(words, ""), "accessasuser") {
		return true
	}
	readOnly := slices.Contains(words, "readonly")
	for _, w := range words {
		switch w {
		case "admin", "full", "fullcontrol", "impersonation":
			return true
		case "write", "readwrite", "manage", "send", "modify", "delete":
			if !readOnly {
				return true
			}
		}
	}
	return false
}
