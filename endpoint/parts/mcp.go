package parts

import (
	"regexp"
	"strings"
)

// MCPServer is the declared identity of one MCP server. Package is the
// package a launcher runs, Host is the host of a remote server. Environment,
// headers and other arguments are never read.
type MCPServer struct{ Name, Launcher, Package, Host string }

// MCPServers finds the servers in a decoded document. key is a dotted path in
// which "*" matches any key. When the last segment is "*", each match is one
// server named by its key; otherwise the node is a map of servers by name, or
// a list of servers named by their "name".
func MCPServers(doc any, key string) []MCPServer {
	segs := strings.Split(key, ".")
	if len(segs) == 0 || key == "" {
		return nil
	}
	var out []MCPServer
	if segs[len(segs)-1] == "*" {
		for _, parent := range walk(doc, segs[:len(segs)-1]) {
			m := asMap(parent)
			for _, name := range sortedKeys(m) {
				if d := asMap(m[name]); d != nil {
					out = append(out, ServerFrom(name, d))
				}
			}
		}
		return out
	}
	for _, node := range walk(doc, segs) {
		switch t := node.(type) {
		case map[string]any:
			for _, name := range sortedKeys(t) {
				if d := asMap(t[name]); d != nil {
					out = append(out, ServerFrom(name, d))
				}
			}
		case []any:
			for _, e := range t {
				if d := asMap(e); d != nil {
					if name, ok := d["name"].(string); ok {
						out = append(out, ServerFrom(name, d))
					}
				}
			}
		}
	}
	return out
}

func walk(node any, segs []string) []any {
	if len(segs) == 0 {
		return []any{node}
	}
	m := asMap(node)
	if m == nil {
		return nil
	}
	if segs[0] == "*" {
		var out []any
		for _, k := range sortedKeys(m) {
			out = append(out, walk(m[k], segs[1:])...)
		}
		return out
	}
	child, ok := m[segs[0]]
	if !ok {
		return nil
	}
	return walk(child, segs[1:])
}

var (
	pkgRe      = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9._/-]{0,200}(:[A-Za-z0-9._-]{1,128})?$`)
	launcherRe = regexp.MustCompile(`^[a-z0-9._+-]{1,64}$`)
)

var dockerValueFlags = map[string]bool{
	"-e": true, "--env": true, "-v": true, "--volume": true, "--name": true,
	"--network": true, "-p": true, "--publish": true, "--mount": true,
	"-w": true, "--workdir": true, "-u": true, "--user": true,
	"--entrypoint": true, "--platform": true, "--env-file": true,
}

var packageValueFlags = map[string]bool{"-p": true, "--package": true, "--from": true}

// ServerFrom reads one server declaration.
func ServerFrom(name string, decl map[string]any) MCPServer {
	s := MCPServer{Name: name}
	cmd := strings.TrimSpace(str(decl["command"]))
	if cmd != "" {
		base := cmd
		if i := strings.LastIndexAny(base, `/\`); i >= 0 {
			base = base[i+1:]
		}
		base = strings.ToLower(base)
		for _, suf := range []string{".cmd", ".exe"} {
			base = strings.TrimSuffix(base, suf)
		}
		if launcherRe.MatchString(base) {
			s.Launcher = base
		}
		s.Package = launchedPackage(base, stringList(decl["args"]))
	}
	for _, k := range []string{"url", "serverUrl", "httpUrl"} {
		if h := hostOf(str(decl[k])); h != "" {
			s.Host = h
			break
		}
	}
	return s
}

func launchedPackage(launcher string, args []string) string {
	var pkg string
	switch launcher {
	case "npx":
		pkg = firstOperand(args, packageValueFlags, false)
		pkg = stripVersion(pkg)
	case "uvx":
		pkg = firstOperand(args, packageValueFlags, true)
		pkg = stripVersion(pkg)
	case "pipx":
		pkg = firstOperand(afterWord(args, "run"), packageValueFlags, false)
		pkg = stripVersion(pkg)
	case "docker":
		pkg = firstOperand(afterWord(args, "run"), dockerValueFlags, false)
		if i := strings.Index(pkg, "@"); i >= 0 {
			pkg = pkg[:i]
		}
	default:
		return ""
	}
	if !pkgRe.MatchString(pkg) {
		return ""
	}
	return pkg
}

// afterWord returns the arguments after the first one equal to word, or nil.
func afterWord(args []string, word string) []string {
	for i, a := range args {
		if a == word {
			return args[i+1:]
		}
	}
	return nil
}

// firstOperand returns the first argument that is not a flag, skipping the
// value of each flag in skip. With fromIsPackage, the value of --from is the
// package.
func firstOperand(args []string, skip map[string]bool, fromIsPackage bool) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if fromIsPackage {
			if a == "--from" && i+1 < len(args) {
				return args[i+1]
			}
			if strings.HasPrefix(a, "--from=") {
				return strings.TrimPrefix(a, "--from=")
			}
		}
		if strings.HasPrefix(a, "-") {
			if skip[a] {
				i++
			}
			continue
		}
		return a
	}
	return ""
}

// stripVersion cuts a version off a package spec: "pkg@1.2",
// "@scope/pkg@1.2" and "pkg==1.2".
func stripVersion(p string) string {
	if i := strings.Index(p, "=="); i >= 0 {
		p = p[:i]
	}
	if i := strings.LastIndex(p, "@"); i > 0 {
		p = p[:i]
	}
	return p
}
