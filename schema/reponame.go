package schema

import (
	"net/url"
	"strings"
)

// RepoName reads a repo's address the way a build labels an image with it
// (https://github.com/acme/agent, https://github.com/acme/agent.git,
// git@github.com:acme/agent.git, github.com/acme/agent) and gives it as host/path,
// lowercase, the spelling a repo fingerprint uses, or false when it is not one. A
// user, a port, a query, a fragment or a path of fewer than two parts is not a repo.
func RepoName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if host, path, ok := strings.Cut(strings.TrimPrefix(s, "git@"), ":"); strings.HasPrefix(s, "git@") && ok {
		s = host + "/" + path
	} else if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.Fragment != "" ||
			(u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "git" && u.Scheme != "ssh") {
			return "", false
		}
		s = u.Host + u.Path
	}
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git"))
	if len(s) > maxRepoLen || !repoShape.MatchString(s) {
		return "", false
	}
	return s, true
}
