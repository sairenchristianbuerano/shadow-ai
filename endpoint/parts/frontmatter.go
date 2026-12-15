package parts

import (
	"strings"

	"github.com/trustabl/shadow-ai/endpoint/internal/yamlish"
)

// readFrontmatter returns the frontmatter of a Markdown file as a map.
// present is false when the file has none. When the block does not parse as
// YAML, it falls back to the block's top-level "key: value" lines for the
// given keys only; err is set when that finds none of them.
func readFrontmatter(data []byte, keys ...string) (m map[string]any, present bool, err error) {
	fm, ok := yamlish.Frontmatter(data)
	if !ok {
		return nil, false, nil
	}
	v, perr := yamlish.Parse(fm)
	if perr == nil {
		switch t := v.(type) {
		case nil:
			return map[string]any{}, true, nil
		case map[string]any:
			return t, true, nil
		}
		return nil, true, errNotMap
	}
	fb := lineFallback(fm, keys)
	if len(fb) == 0 {
		return nil, true, perr
	}
	return fb, true, nil
}

type partsError string

func (e partsError) Error() string { return string(e) }

const errNotMap = partsError("frontmatter is not a mapping")

// lineFallback reads the top-level "key: value" lines of a block, for the
// wanted keys only. A key line with no value followed by indented "- item"
// lines is a list.
func lineFallback(fm []byte, keys []string) map[string]any {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	out := map[string]any{}
	lines := strings.Split(strings.ReplaceAll(string(fm), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if l == "" || l[0] == ' ' || l[0] == '\t' || l[0] == '#' || l[0] == '-' {
			continue
		}
		var key, val string
		if j := strings.Index(l, ": "); j >= 0 {
			key, val = l[:j], strings.TrimSpace(l[j+2:])
		} else if strings.HasSuffix(l, ":") {
			key = strings.TrimSuffix(l, ":")
		} else {
			continue
		}
		key = strings.TrimSpace(key)
		if !want[key] {
			continue
		}
		if val == "" {
			var items []any
			for i+1 < len(lines) {
				n := lines[i+1]
				t := strings.TrimSpace(n)
				if t == "" {
					i++
					continue
				}
				if (n[0] != ' ' && n[0] != '\t') || !strings.HasPrefix(t, "-") {
					break
				}
				items = append(items, unquote(strings.TrimSpace(strings.TrimPrefix(t, "-"))))
				i++
			}
			if items != nil {
				out[key] = items
			}
			continue
		}
		if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
			var items []any
			for _, p := range strings.Split(val[1:len(val)-1], ",") {
				if p = unquote(strings.TrimSpace(p)); p != "" {
					items = append(items, p)
				}
			}
			out[key] = items
			continue
		}
		out[key] = unquote(val)
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
