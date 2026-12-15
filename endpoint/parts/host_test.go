package parts

import "testing"

func TestHostOf(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"https://mcp.example.com/sse", "mcp.example.com"},
		{"https://user:pw@mcp.example.com:8443/x", "mcp.example.com"},
		{"https://MCP.Example.com", "mcp.example.com"},
		{"https://[2001:db8::1]:8080/x", "2001:db8::1"},
		{"git@github.example.com:acme/x.git", "github.example.com"},
		{"https://AbC/dEf+gh==@mcp.example.com/sse", ""},
		{"https://a.example.com/path@b.example.com?x=1", ""},
		{"https://a.example.com/path?mail=x@y", "a.example.com"},
		{"https://a.example.com#frag@x", "a.example.com"},
		{"https://bad host/x", ""},
		{"https://a+b.example.com/x", ""},
		{"https://a:b:c/x", ""},
		{"https://[not-an-ip]/x", ""},
		{"", ""},
	} {
		if got := hostOf(c.in); got != c.want {
			t.Errorf("hostOf(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
