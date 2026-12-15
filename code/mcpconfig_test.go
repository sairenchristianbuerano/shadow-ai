package code

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestMCPServerNames(t *testing.T) {
	cases := []struct {
		name, data, format, key string
		want                    []string
		read                    bool
	}{
		{"json", `{"mcpServers":{"github":{"command":"PLANTED npx x"},"db":{}}}`, "json", "mcpServers", []string{"db", "github"}, true},
		{"jsonc", "{\"servers\": {\"a\": {}, // note\n \"b\": {},}, /* c */}", "jsonc", "servers", []string{"a", "b"}, true},
		{"toml", "[mcp_servers.docs]\ncommand = \"x\"\n[mcp_servers.\"my srv\"]\n[mcp_servers.docs.env]\n", "toml", "mcp_servers.*", []string{"docs", "my srv"}, true},
		{"yaml", "name: x\n", "yaml", "mcpServers", nil, false},
		{"broken", `{"mcpServers": {`, "json", "mcpServers", nil, false},
	}
	for _, c := range cases {
		got, read := mcpServerNames([]byte(c.data), c.format, c.key)
		if !reflect.DeepEqual(got, c.want) || read != c.read {
			t.Errorf("%s: got %v %v, want %v %v", c.name, got, read, c.want, c.read)
		}
		if strings.Contains(strings.Join(got, ","), "PLANTED") {
			t.Errorf("%s: leaked a value", c.name)
		}
	}
}

func TestMCPServerNames_CapAndLabels(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"mcpServers":{"bad\nname":{}`)
	for i := 0; i < 70; i++ {
		fmt.Fprintf(&sb, `,"srv%02d":{}`, i)
	}
	sb.WriteString("}}")
	got, read := mcpServerNames([]byte(sb.String()), "json", "mcpServers")
	if !read || len(got) != 64 {
		t.Fatalf("got %d names, read=%v", len(got), read)
	}
	for _, n := range got {
		if strings.Contains(n, "\n") {
			t.Fatalf("newline kept in %q", n)
		}
	}
}

func TestValidLabel(t *testing.T) {
	if !validLabel("My srv-1 (x)", 64) || validLabel("", 64) || validLabel(" a", 64) || validLabel("a ", 64) ||
		validLabel("a\tb", 64) || validLabel(strings.Repeat("a", 65), 64) || validLabel("a;b", 64) {
		t.Fatal("validLabel misjudged")
	}
}
