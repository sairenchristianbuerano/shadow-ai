package schema

import (
	"regexp"
	"slices"
	"strings"
)

// A value that passed its shape check can still be a credential that landed in
// the wrong field. These checks refuse it. They are a net for accidents, not a
// proof: an ordinary word cannot be told from a password, and a random string in
// a field whose real values are random (evidenceField.highEntropy) passes. The
// shapes do most of the work, by leaving no room for a sentence, a URL or a
// document in any field but a short name.

// credentialShape is how well-known credentials look, wherever one starts in a
// value, so one with something stuck on the front of it (ci-AKIA...) is still seen.
// It is a known prefix at the start of a word and then, somewhere after it, 16 letters
// and digits in a row, or AWS's exact form. Python packages such as hf_transfer and
// sk-learn begin the same way, and have no such run.
var credentialShape = regexp.MustCompile(`(^|[^A-Za-z0-9])(` +
	`(AKIA|ASIA)[A-Z0-9]{16}` + `|` +
	`(sk-|sk_|pk_|rk_|ghp_|gho_|ghu_|ghs_|ghr_|github_pat_|glpat-|xox[abprs]-|AIza|ya29\.|eyJ|npm_|pypi-|hf_|whsec_|SG\.|dop_v1_)[A-Za-z0-9._-]*?[A-Za-z0-9]{16}` +
	`)`)

// userinfo is credentials written before a host, as in svc:password@db.
var userinfo = regexp.MustCompile(`^[^:@/]+:[^:@/]+@`)

// credentialMark reports whether s bears a credential's known mark: one of those
// shapes, a PEM header, a URL or a user and password before a host. These hold for a
// value of any shape.
func credentialMark(s string) bool {
	return strings.Contains(s, "-----BEGIN") || strings.Contains(s, "://") ||
		userinfo.MatchString(s) || credentialShape.MatchString(s)
}

// looksSecret reports whether s bears a credential's mark, or holds a long run
// that looks random.
func looksSecret(s string) bool {
	return credentialMark(s) || hasRandomRun(s, false)
}

// pathLooksSecret is looksSecret for a path on a machine, where a long run of hex
// is ordinary: a package store names directories by their hash.
func pathLooksSecret(s string) bool {
	return credentialMark(s) || hasRandomRun(s, true)
}

// minRandomRun is the shortest run taken for a token. 20 matches the shortest
// common credentials.
const minRandomRun = 20

// hasRandomRun looks for a long run of base64's characters whose letters and
// digits change class often. A capital followed by a small letter is how a word
// starts, so it does not count. Random text changes on over 40 percent of its
// characters even so, and an identifier does not: CamelCase changes once a word, and
// a route has few changes for its length. All one class is not caught: that is the
// limit of looking at a value.
func hasRandomRun(s string, allowHex bool) bool {
	start := -1
	for i := 0; i <= len(s); i++ {
		inRun := i < len(s) && isBase64Char(s[i])
		switch {
		case inRun && start < 0:
			start = i
		case !inRun && start >= 0:
			if randomLooking(s[start:i], allowHex) {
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

// lowerHex matches a segment a package store would name by its hash.
var lowerHex = regexp.MustCompile(`^[0-9a-f]+$`)

func randomLooking(run string, allowHex bool) bool {
	if allowHex {
		kept := strings.Split(run, "/")
		kept = slices.DeleteFunc(kept, func(seg string) bool {
			return len(seg) >= minRandomRun && lowerHex.MatchString(seg)
		})
		run = strings.Join(kept, "/")
	}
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
