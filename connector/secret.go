package connector

import (
	"regexp"
	"strings"
)

// looksLikeCredential reports whether s bears a credential's known mark, or
// holds a long run that looks random. It matches the report schema's own check
// (the marks and the random-run test, without the allowance for hex). It is a
// copy because the schema keeps that check unexported. A provider's error code
// that trips it is dropped, since a body can echo a secret back in a field that
// is shaped like a code.
func looksLikeCredential(s string) bool {
	return strings.Contains(s, "-----BEGIN") || strings.Contains(s, "://") ||
		userinfo.MatchString(s) || credentialShape.MatchString(s) || hasRandomRun(s)
}

// credentialShape is how well-known credentials look, wherever one starts in a
// value: a known prefix at the start of a word and then, somewhere after it, 16
// letters and digits in a row, or the exact form of a cloud access key id.
var credentialShape = regexp.MustCompile(`(^|[^A-Za-z0-9])(` +
	`(AKIA|ASIA)[A-Z0-9]{16}` + `|` +
	`(sk-|sk_|pk_|rk_|ghp_|gho_|ghu_|ghs_|ghr_|github_pat_|glpat-|xox[abprs]-|AIza|ya29\.|eyJ|npm_|pypi-|hf_|whsec_|SG\.|dop_v1_)[A-Za-z0-9._-]*?[A-Za-z0-9]{16}` +
	`)`)

// userinfo is credentials written before a host, as in svc:password@db.
var userinfo = regexp.MustCompile(`^[^:@/]+:[^:@/]+@`)

// minRandomRun is the shortest run taken for a token.
const minRandomRun = 20

// hasRandomRun looks for a long run of base64's characters whose letters and
// digits change class often. A capital followed by a small letter is how a word
// starts, so it does not count.
func hasRandomRun(s string) bool {
	start := -1
	for i := 0; i <= len(s); i++ {
		inRun := i < len(s) && isBase64Char(s[i])
		switch {
		case inRun && start < 0:
			start = i
		case !inRun && start >= 0:
			if randomLooking(s[start:i]) {
				return true
			}
			start = -1
		}
	}
	return false
}

func isBase64Char(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '+' || c == '/' || c == '='
}

func randomLooking(run string) bool {
	var classes []byte
	for i := 0; i < len(run); i++ {
		c := run[i]
		switch {
		case c >= '0' && c <= '9':
			classes = append(classes, 'd')
		case c >= 'a' && c <= 'z':
			classes = append(classes, 'l')
		case c >= 'A' && c <= 'Z':
			classes = append(classes, 'u')
		}
	}
	if len(classes) < minRandomRun {
		return false
	}
	changes := 0
	for i := 1; i < len(classes); i++ {
		if classes[i] != classes[i-1] && !(classes[i-1] == 'u' && classes[i] == 'l') {
			changes++
		}
	}
	return changes*3 >= len(classes)-1
}
