package code

import (
	"encoding/json"
	"sort"
	"strings"
)

const (
	maxServerNames = 64
	maxServerLabel = 128
)

// mcpServerNames returns the sorted server names an MCP client config holds
// under key. Only names are read, never commands, arguments or values. read is
// false when the format is not read or the file does not parse.
func mcpServerNames(data []byte, format, key string) (names []string, read bool) {
	var raw []string
	switch format {
	case "json", "jsonc":
		if format == "jsonc" {
			data = stripJSONC(data)
		}
		var cur interface{}
		if err := json.Unmarshal(data, &cur); err != nil {
			return nil, false
		}
		for _, part := range strings.Split(key, ".") {
			obj, ok := cur.(map[string]interface{})
			if !ok {
				return nil, false
			}
			next, present := obj[part]
			if !present {
				return nil, true
			}
			cur = next
		}
		obj, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		for n := range obj {
			raw = append(raw, n)
		}
	case "toml":
		prefix := strings.TrimSuffix(key, "*")
		raw = tomlTableNames(string(data), prefix)
	default:
		return nil, false
	}
	seen := map[string]bool{}
	for _, n := range raw {
		if validLabel(n, maxServerLabel) && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) > maxServerNames {
		names = names[:maxServerNames]
	}
	return names, true
}

// tomlTableNames returns the first name segment after prefix in every table
// header such as [prefix.name] or [prefix."name".sub].
func tomlTableNames(data, prefix string) []string {
	var out []string
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "[") || strings.HasPrefix(t, "[[") {
			continue
		}
		end := strings.Index(t, "]")
		if end < 0 {
			continue
		}
		h := strings.TrimSpace(t[1:end])
		if !strings.HasPrefix(h, prefix) {
			continue
		}
		rest := h[len(prefix):]
		var name string
		if strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, `'`) {
			q := rest[:1]
			e := strings.Index(rest[1:], q)
			if e < 0 {
				continue
			}
			name = rest[1 : 1+e]
		} else {
			e := strings.IndexAny(rest, ". ")
			if e < 0 {
				e = len(rest)
			}
			name = rest[:e]
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// stripJSONC removes comments and trailing commas outside strings.
func stripJSONC(in []byte) []byte {
	noComments := make([]byte, 0, len(in))
	inStr, esc := false, false
	for i := 0; i < len(in); i++ {
		c := in[i]
		if inStr {
			noComments = append(noComments, c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch {
		case c == '"':
			inStr = true
			noComments = append(noComments, c)
		case c == '/' && i+1 < len(in) && in[i+1] == '/':
			for i < len(in) && in[i] != '\n' {
				i++
			}
			noComments = append(noComments, '\n')
		case c == '/' && i+1 < len(in) && in[i+1] == '*':
			i += 2
			for i+1 < len(in) && !(in[i] == '*' && in[i+1] == '/') {
				i++
			}
			i++
			noComments = append(noComments, ' ')
		default:
			noComments = append(noComments, c)
		}
	}
	out := make([]byte, 0, len(noComments))
	inStr, esc = false, false
	for i := 0; i < len(noComments); i++ {
		c := noComments[i]
		if inStr {
			out = append(out, c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
		}
		if c == ',' {
			j := i + 1
			for j < len(noComments) && (noComments[j] == ' ' || noComments[j] == '\t' || noComments[j] == '\n' || noComments[j] == '\r') {
				j++
			}
			if j < len(noComments) && (noComments[j] == '}' || noComments[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}
