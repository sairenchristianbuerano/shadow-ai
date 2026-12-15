package code

import (
	"regexp"
	"strings"

	"github.com/trustabl/shadow-ai/schema"
)

// Owner words, the schema's owner block.
const (
	ViaCodeOwners = "codeowners"
	ViaCommitter  = "committer"
)

// OwnerClaim is the owner claim handed to correlation. Via is "codeowners" or
// "committer" (empty when nothing was found), Person the address it names and
// OwnerLooked says every lookup that applies ran. Account is always empty in a
// code scan.
type OwnerClaim struct {
	Via, Account, Person string
	OwnerLooked          bool
}

const (
	maxOwnerRules   = 10000
	maxOwnerLineLen = 4096
)

type ownerRule struct {
	re    *regexp.Regexp
	owner string // empty when the rule names no usable address
}

// codeOwners holds CODEOWNERS rules in file order.
type codeOwners struct{ rules []ownerRule }

// parseCodeOwners reads a CODEOWNERS file. Only plain addresses count as owners;
// team handles do not, so a path owned by a team has no owner here.
func parseCodeOwners(data []byte) codeOwners {
	var c codeOwners
	for _, line := range strings.Split(string(data), "\n") {
		if len(line) > maxOwnerLineLen {
			continue
		}
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") || strings.HasPrefix(line, "^[") {
			continue
		}
		fields := strings.Fields(line)
		var owner string
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "#") {
				break
			}
			a := strings.ToLower(f)
			if owner == "" && strings.Contains(a, "@") && !strings.HasPrefix(a, "@") && schema.ValidPerson(a) {
				owner = a
			}
		}
		pat := fields[0]
		if strings.HasPrefix(pat, `\#`) {
			pat = pat[1:]
		}
		re, ok := ownerPattern(pat)
		if !ok {
			continue
		}
		c.rules = append(c.rules, ownerRule{re: re, owner: owner})
		if len(c.rules) >= maxOwnerRules {
			break
		}
	}
	return c
}

// ownerPattern turns a CODEOWNERS pattern into a regexp over slash paths.
func ownerPattern(p string) (*regexp.Regexp, bool) {
	anchored := false
	if strings.HasPrefix(p, "/") {
		anchored = true
		p = strings.TrimLeft(p, "/")
	}
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimRight(p, "/")
	if p == "" {
		return nil, false
	}
	if strings.Contains(p, "/") {
		anchored = true
	}
	lastSeg := p[strings.LastIndex(p, "/")+1:]
	endsDeep := strings.HasSuffix(p, "/**")

	var b strings.Builder
	if anchored {
		b.WriteString("^")
	} else {
		b.WriteString("^(?:.*/)?")
	}
	for i := 0; i < len(p); {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case p[i:] == "/**":
			b.WriteString("/.*")
			i += 3
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i += 2
		case p[i] == '*':
			b.WriteString("[^/]*")
			i++
		case p[i] == '?':
			b.WriteString("[^/]")
			i++
		case p[i] == '\\' && i+1 < len(p):
			b.WriteString(regexp.QuoteMeta(p[i+1 : i+2]))
			i += 2
		default:
			b.WriteString(regexp.QuoteMeta(p[i : i+1]))
			i++
		}
	}
	switch {
	case dirOnly:
		b.WriteString("/.*")
	case !endsDeep && !strings.ContainsAny(lastSeg, "*?"):
		b.WriteString("(?:/.*)?")
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, false
	}
	return re, true
}

// ownerOf gives the address owning path (slash form, no leading slash), or false
// when the last matching rule names none or nothing matches.
func (c codeOwners) ownerOf(path string) (string, bool) {
	path = strings.TrimPrefix(path, "/")
	for i := len(c.rules) - 1; i >= 0; i-- {
		if c.rules[i].re.MatchString(path) {
			return c.rules[i].owner, c.rules[i].owner != ""
		}
	}
	return "", false
}
