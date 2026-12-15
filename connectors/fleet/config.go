package fleet

import (
	"strconv"
	"strings"
)

// maxConfig is the largest fleetctl config file that is read. A bigger one is
// read as nothing.
const maxConfig = 64 << 10

// fleetContext is one named context of the fleetctl config.
type fleetContext struct {
	Address, Token, URLPrefix string
}

// parseConfig reads the contexts of a fleetctl config file. It is line based
// and reads only the YAML shape fleetctl writes: "contexts:" at indent 0, a
// context name at indent 2 and "key: value" at indent 4. Deeper lines and
// lines with a tab are skipped. It returns nil for a file that is too big or
// holds no context.
func parseConfig(data []byte) map[string]fleetContext {
	if len(data) > maxConfig {
		return nil
	}
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	out := map[string]fleetContext{}
	inContexts := false
	current := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "\t") {
			continue
		}
		body := strings.TrimLeft(line, " ")
		if body == "" || strings.HasPrefix(body, "#") {
			continue
		}
		indent := len(line) - len(body)
		key, rest, ok := strings.Cut(body, ":")
		if !ok {
			continue
		}
		switch {
		case indent == 0:
			inContexts = strings.TrimSpace(key) == "contexts"
			current = ""
		case !inContexts:
		case indent == 2:
			current = parseValue(key)
			if _, seen := out[current]; !seen && current != "" {
				out[current] = fleetContext{}
			}
		case indent == 4 && current != "":
			c := out[current]
			switch strings.TrimSpace(key) {
			case "address":
				c.Address = parseValue(rest)
			case "token":
				c.Token = parseValue(rest)
			case "url-prefix":
				c.URLPrefix = parseValue(rest)
			}
			out[current] = c
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseValue reads one YAML scalar: a double or single quoted string, or a
// plain value cut at " #". Null, ~ and anything that holds a line break read
// as empty.
func parseValue(raw string) string {
	s := strings.TrimSpace(raw)
	var v string
	switch {
	case strings.HasPrefix(s, `"`):
		end := closingQuote(s)
		if end < 0 || !onlyComment(s[end+1:]) {
			return ""
		}
		u, err := strconv.Unquote(s[:end+1])
		if err != nil {
			return ""
		}
		v = u
	case strings.HasPrefix(s, "'"):
		var b strings.Builder
		i := 1
		closed := false
		for i < len(s) {
			if s[i] == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i += 2
					continue
				}
				closed = true
				i++
				break
			}
			b.WriteByte(s[i])
			i++
		}
		if !closed || !onlyComment(s[i:]) {
			return ""
		}
		v = b.String()
	default:
		if i := strings.Index(s, " #"); i >= 0 {
			s = s[:i]
		}
		v = strings.TrimSpace(s)
		if v == "null" || v == "~" {
			return ""
		}
	}
	if strings.ContainsAny(v, "\r\n") {
		return ""
	}
	return v
}

// closingQuote is the index of the quote that closes the double quoted string
// at the start of s, or -1.
func closingQuote(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// onlyComment reports whether what follows a quoted value is empty or a
// comment.
func onlyComment(rest string) bool {
	rest = strings.TrimSpace(rest)
	return rest == "" || strings.HasPrefix(rest, "#")
}

// joinBase puts the url-prefix after the address: no slash at the end of the
// address, and the prefix with one leading slash and none at the end.
func joinBase(address, prefix string) string {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		return address
	}
	return address + "/" + prefix
}
