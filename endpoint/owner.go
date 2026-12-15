package endpoint

import (
	"errors"
	"strings"

	"github.com/trustabl/shadow-ai/endpoint/internal/safefs"
	"github.com/trustabl/shadow-ai/schema"
)

// OwnerClaim says who a home's items belong to, for correlation.
type OwnerClaim struct {
	Via         string // "home_account" (weak) or "person_domain" (strong)
	Account     string // the home folder's account
	Person      string // an address, or "" when none was found
	OwnerLooked bool   // every owner field file was tried, none refused or skipped
}

// readOwnerAddress returns the home's owner address from the bundle's owner
// fields (git config), lower case, or "" when none passes the schema. looked
// is true when every owner field file was tried and none was refused or
// skipped; a file that is not there counts as looked.
func readOwnerAddress(s *scanner, h Home) (addr string, looked bool) {
	looked = true
	for _, of := range s.bundle.OwnerFields {
		if of.Format != "gitconfig" {
			continue
		}
		section, key, ok := strings.Cut(of.Key, ".")
		if !ok {
			continue
		}
		for _, f := range of.Files {
			data, err := s.fs.ReadFile(s.homePath(h, f), "config")
			if err != nil {
				if !errors.Is(err, safefs.ErrNotExist) {
					looked = false
				}
				continue
			}
			v := strings.ToLower(gitconfigValue(string(data), section, key))
			if addr == "" && schema.ValidPerson(v) {
				addr = v
			}
		}
	}
	return addr, looked
}

// gitconfigValue finds key in the plain [section] (no subsection), last
// definition winning as git does.
func gitconfigValue(text, section, key string) string {
	in := false
	val := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			end := strings.Index(line, "]")
			if end < 0 {
				in = false
				continue
			}
			in = strings.EqualFold(strings.TrimSpace(line[1:end]), section)
			line = strings.TrimSpace(line[end+1:])
			if line == "" {
				continue
			}
		}
		if !in {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), key) {
			continue
		}
		val = unquoteGitValue(v)
	}
	return val
}

// unquoteGitValue drops quotes and a trailing # or ; comment.
func unquoteGitValue(v string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == '"':
			quoted = !quoted
		case c == '\\' && quoted && i+1 < len(v):
			i++
			b.WriteByte(v[i])
		case (c == '#' || c == ';') && !quoted:
			return strings.TrimSpace(b.String())
		default:
			b.WriteByte(c)
		}
	}
	return strings.TrimSpace(b.String())
}
