package code

import (
	"encoding/json"
	"encoding/xml"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	pepName     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*`)
	gradleCoord = regexp.MustCompile(`["']([A-Za-z0-9_.-]+):([A-Za-z0-9_.-]+)(?::[^"'\s]*)?["']`)
	nugetRef    = regexp.MustCompile(`(?i)<(?:PackageReference|PackageVersion)\b[^>]*\bInclude\s*=\s*"([^"]+)"`)
	nugetPkg    = regexp.MustCompile(`(?i)<package\b[^>]*\bid\s*=\s*"([^"]+)"`)
)

// isManifest reports whether the slash path names a dependency manifest.
func isManifest(rel string) bool {
	eco, _ := manifestKind(rel)
	return eco != ""
}

// manifestKind returns the ecosystem and parser name for a manifest path.
func manifestKind(rel string) (eco, kind string) {
	base := path.Base(rel)
	lower := strings.ToLower(base)
	switch {
	case base == "package.json":
		return "npm", "package.json"
	case base == "pyproject.toml":
		return "pypi", "pyproject"
	case base == "Pipfile":
		return "pypi", "pipfile"
	case strings.HasPrefix(lower, "requirements") && strings.HasSuffix(lower, ".txt"):
		return "pypi", "requirements"
	case strings.HasSuffix(lower, ".txt") && path.Base(path.Dir(rel)) == "requirements":
		return "pypi", "requirements"
	case base == "go.mod":
		return "go", "gomod"
	case base == "pom.xml":
		return "maven", "pom"
	case strings.HasSuffix(lower, ".gradle"), strings.HasSuffix(lower, ".gradle.kts"), base == "libs.versions.toml":
		return "maven", "gradle"
	case strings.HasSuffix(lower, ".csproj"), strings.HasSuffix(lower, ".fsproj"), strings.HasSuffix(lower, ".vbproj"),
		base == "Directory.Packages.props", base == "packages.config":
		return "nuget", "nuget"
	}
	return "", ""
}

// ecosystemLanguage maps a package ecosystem to its source language.
func ecosystemLanguage(ecosystem string) string {
	switch ecosystem {
	case "npm":
		return "javascript"
	case "pypi":
		return "python"
	case "go":
		return "go"
	case "maven":
		return "java"
	case "nuget":
		return "csharp"
	}
	return ""
}

// manifestPackages returns the ecosystem and sorted distinct package names a
// manifest declares. The ecosystem is empty when rel is not a manifest.
func manifestPackages(rel string, data []byte) (string, []string) {
	eco, kind := manifestKind(rel)
	if eco == "" {
		return "", nil
	}
	set := map[string]bool{}
	switch kind {
	case "package.json":
		var m map[string]json.RawMessage
		if json.Unmarshal(data, &m) == nil {
			for _, k := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
				var deps map[string]json.RawMessage
				if json.Unmarshal(m[k], &deps) == nil {
					for n := range deps {
						set[n] = true
					}
				}
			}
		}
	case "pyproject":
		tomlDeps(string(data), false, set)
	case "pipfile":
		tomlDeps(string(data), true, set)
	case "requirements":
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if i := strings.Index(line, " #"); i >= 0 {
				line = line[:i]
			}
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") || strings.Contains(line, "://") {
				continue
			}
			if n := pepName.FindString(line); n != "" {
				set[n] = true
			}
		}
	case "gomod":
		goModDeps(string(data), set)
	case "pom":
		pomDeps(data, set)
	case "gradle":
		for _, m := range gradleCoord.FindAllStringSubmatch(string(data), -1) {
			set[m[1]+":"+m[2]] = true
		}
	case "nuget":
		for _, re := range []*regexp.Regexp{nugetRef, nugetPkg} {
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				set[m[1]] = true
			}
		}
	}
	if len(set) == 0 {
		return eco, nil
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return eco, names
}

func goModDeps(data string, set map[string]bool) {
	inBlock := false
	for _, line := range strings.Split(data, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch {
		case inBlock:
			if f[0] == ")" {
				inBlock = false
			} else {
				set[f[0]] = true
			}
		case f[0] == "require" && len(f) >= 2 && f[1] == "(":
			inBlock = true
		case f[0] == "require" && len(f) >= 2:
			set[f[1]] = true
		}
	}
}

type pomDep struct {
	Group    string `xml:"groupId"`
	Artifact string `xml:"artifactId"`
}

type pomDoc struct {
	Deps    []pomDep `xml:"dependencies>dependency"`
	Managed []pomDep `xml:"dependencyManagement>dependencies>dependency"`
}

func pomDeps(data []byte, set map[string]bool) {
	var p pomDoc
	_ = xml.Unmarshal(data, &p)
	for _, d := range append(p.Deps, p.Managed...) {
		g, a := strings.TrimSpace(d.Group), strings.TrimSpace(d.Artifact)
		if g != "" && a != "" {
			set[g+":"+a] = true
		}
	}
}

// tomlScan holds bracket state across lines of a TOML array value.
type tomlScan struct {
	bracket, brace int
}

// scanValue walks one line of TOML. When collect is set it adds quoted strings
// found directly inside an array (not inside an inline table) to set.
func (s *tomlScan) scanValue(line string, collect bool, set map[string]bool) {
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '#':
			return
		case '[':
			s.bracket++
		case ']':
			s.bracket--
		case '{':
			s.brace++
		case '}':
			s.brace--
		case '"', '\'':
			j := i + 1
			for j < len(line) && line[j] != c {
				j++
			}
			if collect && s.bracket >= 1 && s.brace == 0 && j <= len(line) {
				if n := pepName.FindString(line[i+1 : min(j, len(line))]); n != "" {
					set[n] = true
				}
			}
			i = j
		}
	}
}

// tomlDeps reads dependency names from pyproject.toml or a Pipfile.
func tomlDeps(data string, pipfile bool, set map[string]bool) {
	table := ""
	var s tomlScan
	collecting := false
	for _, raw := range strings.Split(data, "\n") {
		line := strings.TrimSpace(raw)
		if s.bracket == 0 && s.brace == 0 && strings.HasPrefix(line, "[") {
			if j := strings.Index(line, "]"); j > 0 && !strings.Contains(line[:j], "=") {
				table = strings.Trim(strings.TrimSpace(line[:j]), "[]")
				table = strings.TrimSpace(table)
				continue
			}
		}
		if s.bracket > 0 || s.brace > 0 {
			s.scanValue(line, collecting, set)
			continue
		}
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(line[:eq]), `"'`)
		collecting = false
		switch tableCollects(table, key, pipfile) {
		case "array":
			collecting = true
			s.scanValue(line[eq+1:], true, set)
		case "key":
			if key != "python" {
				set[key] = true
			}
			s.scanValue(line[eq+1:], false, set)
		default:
			s.scanValue(line[eq+1:], false, set)
		}
	}
}

// tableCollects says how a table's entries are read: "array" for quoted
// requirement strings, "key" for names as keys, "" for nothing.
func tableCollects(table, key string, pipfile bool) string {
	if pipfile {
		if table == "packages" || table == "dev-packages" {
			return "key"
		}
		return ""
	}
	switch {
	case table == "project":
		if key == "dependencies" {
			return "array"
		}
	case table == "project.optional-dependencies", table == "dependency-groups":
		return "array"
	case table == "tool.poetry.dependencies", table == "tool.poetry.dev-dependencies",
		strings.HasPrefix(table, "tool.poetry.group.") && strings.HasSuffix(table, ".dependencies"):
		return "key"
	}
	return ""
}
