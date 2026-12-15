package safefs

import (
	"path"
	"path/filepath"
	"strings"
)

// mpath is a machine path: "/a/b" on unix, or "C:/a/b" with a drive letter.
type mpath struct {
	drive string // "" or an upper-case drive such as "C:"
	segs  []string
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// parse reads an absolute machine path. Backslashes count as separators
// only after a drive letter. The result is cleaned lexically, so no ".."
// ever reaches the OS.
func parse(p string) (mpath, bool) {
	var m mpath
	rest := p
	if len(p) >= 3 && isLetter(p[0]) && p[1] == ':' && (p[2] == '/' || p[2] == '\\') {
		m.drive = strings.ToUpper(p[:2])
		rest = strings.ReplaceAll(p[2:], "\\", "/")
	} else if !strings.HasPrefix(p, "/") {
		return mpath{}, false
	}
	rest = path.Clean(rest)
	rest = strings.Trim(rest, "/")
	if rest != "" {
		m.segs = strings.Split(rest, "/")
	}
	return m, true
}

func (m mpath) String() string {
	return m.drive + "/" + strings.Join(m.segs, "/")
}

func (m mpath) join(seg string) mpath {
	n := mpath{drive: m.drive, segs: make([]string, len(m.segs)+1)}
	copy(n.segs, m.segs)
	n.segs[len(m.segs)] = seg
	return n
}

func (m mpath) prefix(k int) mpath {
	return mpath{drive: m.drive, segs: m.segs[:k]}
}

// hasPrefix reports whether home is an ancestor of (or equal to) m.
// Drive paths compare without regard to case, as Windows does.
func (m mpath) hasPrefix(home mpath) bool {
	if m.drive != home.drive || len(home.segs) > len(m.segs) {
		return false
	}
	for i, s := range home.segs {
		if m.drive != "" {
			if !strings.EqualFold(s, m.segs[i]) {
				return false
			}
		} else if s != m.segs[i] {
			return false
		}
	}
	return true
}

// realPath maps a machine path under root to an OS path.
func realPath(root string, m mpath) string {
	if root == "" {
		return filepath.FromSlash(m.String())
	}
	base := strings.TrimRight(filepath.ToSlash(root), "/")
	s := base
	if m.drive != "" {
		s += "/" + m.drive[:1]
	}
	if len(m.segs) > 0 {
		s += "/" + strings.Join(m.segs, "/")
	}
	if m.drive == "" && len(m.segs) == 0 {
		s += "/"
	}
	return filepath.FromSlash(s)
}

// matchStar matches name against a pattern where only "*" is special and
// matches any run of characters inside one segment.
func matchStar(pat, name string) bool {
	px, nx := 0, 0
	star, mark := -1, 0
	for nx < len(name) {
		switch {
		case px < len(pat) && pat[px] == '*':
			star, mark = px, nx
			px++
		case px < len(pat) && pat[px] == name[nx]:
			px++
			nx++
		case star >= 0:
			px = star + 1
			mark++
			nx = mark
		default:
			return false
		}
	}
	for px < len(pat) && pat[px] == '*' {
		px++
	}
	return px == len(pat)
}
