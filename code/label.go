package code

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// validLabel reports whether s is safe to keep as a name: non-empty, at most
// max bytes, only letters, digits, marks and a short list of punctuation, and
// no leading or trailing space.
func validLabel(s string, max int) bool {
	if s == "" || len(s) > max || !utf8.ValidString(s) {
		return false
	}
	if s[0] == ' ' || s[len(s)-1] == ' ' {
		return false
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			continue
		}
		if strings.ContainsRune(" ._-+()&'/:,#@!", r) {
			continue
		}
		return false
	}
	return true
}
