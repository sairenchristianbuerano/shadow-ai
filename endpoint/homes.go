package endpoint

import (
	"errors"
	"sort"
	"strings"

	"github.com/trustabl/shadow-ai/endpoint/internal/safefs"
	"github.com/trustabl/shadow-ai/endpoint/internal/winreg"
)

const profileListKey = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`

// listHomes returns the homes to read. Elevated, that is every account on
// the machine; otherwise only the current one. others counts the other
// person accounts a non-elevated scan could not read (names are never kept).
// personAccounts counts person homes listed, readable or not.
func listHomes(env Env, fs *safefs.Reader) (homes []Home, personAccounts, others int) {
	fs.Account("", "")
	all := listAll(env, fs, env.Elevated)
	if env.Elevated {
		for _, h := range all {
			if h.Person {
				personAccounts++
			}
		}
		return all, personAccounts, 0
	}
	for _, h := range all {
		if h.Person && !strings.EqualFold(h.Account, env.Current.Account) {
			others++
		}
	}
	if env.Current.Path != "" {
		homes = []Home{env.Current}
	}
	if env.Current.Person {
		personAccounts = 1 + others
	}
	return homes, personAccounts, others
}

func listAll(env Env, fs *safefs.Reader, check bool) []Home {
	var out []Home
	add := func(h Home) {
		if check && !homeReadable(fs, h.Path) {
			return
		}
		out = append(out, h)
	}
	switch env.OS {
	case "darwin":
		ents, err := fs.ReadDir("/Users", "home")
		if err != nil {
			return nil
		}
		for _, e := range ents {
			if !(e.Dir || e.Link) || e.Name == "Shared" || strings.HasPrefix(e.Name, ".") {
				continue
			}
			add(Home{Account: e.Name, Path: "/Users/" + e.Name, Person: true})
		}
	case "linux":
		ents, err := fs.ReadDir("/home", "home")
		if err == nil {
			for _, e := range ents {
				if !(e.Dir || e.Link) || strings.HasPrefix(e.Name, ".") {
					continue
				}
				add(Home{Account: e.Name, Path: "/home/" + e.Name, Person: true})
			}
		}
		if e, err := fs.Stat("/root"); err == nil && (e.Dir || e.Link) {
			add(Home{Account: "root", Path: "/root", Person: false})
		}
	case "windows":
		if env.Registry == nil {
			return nil
		}
		sids, err := env.Registry.SubKeys(winreg.HKLM, profileListKey)
		if err != nil {
			if errors.Is(err, winreg.ErrDenied) {
				fs.Count("read_denied.registry", 1)
			}
			return nil
		}
		sort.Strings(sids)
		for _, sid := range sids {
			if !strings.HasPrefix(sid, "S-1-5-21-") && !strings.HasPrefix(sid, "S-1-12-1-") {
				continue
			}
			vals, err := env.Registry.Values(winreg.HKLM, profileListKey+`\`+sid, "ProfileImagePath")
			if err != nil {
				if errors.Is(err, winreg.ErrDenied) {
					fs.Count("read_denied.registry", 1)
				}
				continue
			}
			p := expandProfilePath(vals["ProfileImagePath"], env.SystemDrive)
			if p == "" {
				continue
			}
			add(Home{Account: p[strings.LastIndex(p, "/")+1:], Path: p, SID: sid, Person: true})
		}
	}
	return out
}

// expandProfilePath turns a ProfileImagePath value into a machine path.
func expandProfilePath(v, systemDrive string) string {
	const tok = "%systemdrive%"
	if len(v) >= len(tok) && strings.EqualFold(v[:len(tok)], tok) {
		v = systemDrive + v[len(tok):]
	}
	v = strings.TrimRight(strings.ReplaceAll(v, `\`, "/"), "/")
	if v == "" || !strings.Contains(v, "/") {
		return ""
	}
	return v
}

// homeReadable reports whether a home folder can be listed. A link, or a
// folder that does not exist, is not a reason to leave the home out.
func homeReadable(fs *safefs.Reader, p string) bool {
	e, err := fs.Stat(p)
	if err != nil || !e.Dir {
		return true
	}
	if _, err := fs.ReadDir(p, "home"); errors.Is(err, safefs.ErrDenied) {
		return false
	}
	return true
}
