package risk

import (
	"slices"
	"strings"
)

const googleAuth = "https://www.googleapis.com/auth/"

// writeNames are whole scopes that let an agent write with no write word in
// their name, such as GitHub's repo and GitLab's api.
var writeNames = []string{
	"api", "codespace", "gist", "project", "public_repo", "repo", "repo:invite",
	"repo:status", "repo_deployment", "security_events", "sudo", "user", "workflow",
}

// signInNames are the OpenID Connect scopes, which only read who the user is.
var signInNames = []string{"address", "email", "offline_access", "openid", "phone", "profile"}

// scopeName lowercases a scope and returns the part that names it, after a
// Google API prefix or a URL's last "/", with its words: the runs of letters
// and digits. whole is true for a scope that is an API's full access.
func scopeName(scope string) (name string, words []string, whole bool) {
	s := strings.ToLower(strings.TrimSpace(scope))
	if s == "https://mail.google.com" || s == "https://mail.google.com/" {
		return s, nil, true
	}
	if rest, ok := strings.CutPrefix(s, googleAuth); ok {
		// A Google scope with no dot is the whole API.
		if rest != "" && !strings.Contains(rest, ".") {
			return rest, nil, true
		}
		s = rest
	} else if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s, strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), false
}

// isReadWord reports whether a scope word names reading only.
func isReadWord(w string) bool {
	switch w {
	case "read", "readonly", "readbasic", "history", "freebusy":
		return true
	}
	return false
}

// PrivilegedScope reports whether one OAuth scope lets an agent write or
// administer: a write or admin scope, or an API's full access. An admin API
// scope counts even when it only reads.
func PrivilegedScope(scope string) bool {
	name, words, whole := scopeName(scope)
	if whole || slices.Contains(writeNames, name) {
		return true
	}
	if strings.Contains(strings.Join(words, ""), "accessasuser") {
		return true
	}
	readOnly := slices.Contains(words, "readonly")
	reads := slices.ContainsFunc(words, isReadWord)
	for _, w := range words {
		switch w {
		case "admin", "full", "fullcontrol", "impersonation":
			return true
		case "write", "readwrite", "manage", "send", "modify", "delete",
			"create", "update", "edit", "insert", "upload", "compose":
			if !readOnly {
				return true
			}
		case "events", "labels", "settings":
			// Google names some read and write scopes with no verb.
			if !reads {
				return true
			}
		}
	}
	return false
}

// ReadScope reports whether one OAuth scope is known only to read: a sign-in
// scope, or a scope with a read word and no write or admin word. A scope that
// is neither this nor privileged is not known, so a grant that holds one
// cannot show the agent has no privileged access.
func ReadScope(scope string) bool {
	if PrivilegedScope(scope) {
		return false
	}
	name, words, _ := scopeName(scope)
	if slices.Contains(signInNames, name) || (len(words) == 2 && words[0] == "userinfo") {
		return true
	}
	return slices.ContainsFunc(words, isReadWord)
}
