package parts

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/endpoint/internal/jsonc"
	"github.com/trustabl/shadow-ai/endpoint/internal/tomlish"
)

func TestMCPServers(t *testing.T) {
	doc, err := jsonc.Decode([]byte(`{"mcpServers":{"a":{"command":"npx","args":["pkg-a"]}},
	  "projects":{"/p/one":{"mcpServers":{"b":{"url":"https://B.Corp.test/x"}}},"/p/two":{"other":1}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := MCPServers(doc, "mcpServers"); len(got) != 1 || got[0].Name != "a" || got[0].Package != "pkg-a" {
		t.Fatalf("%+v", got)
	}
	if got := MCPServers(doc, "projects.*.mcpServers"); len(got) != 1 || got[0].Name != "b" || got[0].Host != "b.corp.test" {
		t.Fatalf("%+v", got)
	}
	toml, err := tomlish.Parse([]byte("[mcp_servers.docs]\ncommand = \"uvx\"\nargs = [\"mcp-docs\"]\n[mcp_servers.web]\nurl = \"https://web.corp.test/mcp\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := MCPServers(toml, "mcp_servers.*")
	if len(got) != 2 || got[0].Name != "docs" || got[0].Package != "mcp-docs" || got[1].Host != "web.corp.test" {
		t.Fatalf("%+v", got)
	}
	cont, _ := jsonc.Decode([]byte(`{"mcpServers":[{"name":"c","command":"docker","args":["run","img/x"]},{"command":"x"}]}`))
	if got := MCPServers(cont, "mcpServers"); len(got) != 1 || got[0].Name != "c" || got[0].Package != "img/x" {
		t.Fatalf("%+v", got)
	}
	vs, _ := jsonc.Decode([]byte(`{"servers":{"v":{"command":"pipx","args":["run","mcp-server-git"]}}}`))
	if got := MCPServers(vs, "servers"); len(got) != 1 || got[0].Package != "mcp-server-git" {
		t.Fatalf("%+v", got)
	}
	if got := MCPServers(doc, "nope.*"); got != nil {
		t.Fatalf("%+v", got)
	}
}

func TestServerFrom(t *testing.T) {
	args := func(a ...string) map[string]any {
		l := make([]any, len(a))
		for i, s := range a {
			l[i] = s
		}
		return l2(l)
	}
	cases := []struct {
		decl     map[string]any
		launcher string
		pkg      string
	}{
		{map[string]any{"command": "npx", "args": args("-y", "@modelcontextprotocol/server-github@1.0")["args"]}, "npx", "@modelcontextprotocol/server-github"},
		{map[string]any{"command": "C:\\bin\\UVX.exe", "args": args("--from", "mcp-server-fetch==1.2", "x")["args"]}, "uvx", "mcp-server-fetch"},
		{map[string]any{"command": "pipx", "args": args("run", "mcp-server-git")["args"]}, "pipx", "mcp-server-git"},
		{map[string]any{"command": "docker", "args": args("run", "-i", "--rm", "-e", "TOKEN", "ghcr.io/acme/mcp:1.2")["args"]}, "docker", "ghcr.io/acme/mcp:1.2"},
		{map[string]any{"command": "npx.cmd", "args": args("-p", "other", "real-pkg")["args"]}, "npx", "real-pkg"},
		{map[string]any{"command": "node", "args": args("server.js")["args"]}, "node", ""},
		{map[string]any{"command": "npx", "args": args("-y", "bad pkg!")["args"]}, "npx", ""},
	}
	for _, c := range cases {
		s := ServerFrom("n", c.decl)
		if s.Launcher != c.launcher || s.Package != c.pkg {
			t.Errorf("%v: %+v", c.decl, s)
		}
	}
	s := ServerFrom("r", map[string]any{"url": "https://mcp.acme.test/sse?key=" + planted})
	if s.Host != "mcp.acme.test" || strings.Contains(fmt.Sprintf("%+v", s), planted) {
		t.Fatalf("%+v", s)
	}
	s = ServerFrom("e", map[string]any{
		"command": "npx", "args": []any{"-y", "pkg", planted},
		"env":     map[string]any{"TOKEN": planted},
		"headers": map[string]any{"Authorization": planted},
	})
	if strings.Contains(fmt.Sprintf("%+v", s), planted) || !reflect.DeepEqual(s, MCPServer{Name: "e", Launcher: "npx", Package: "pkg"}) {
		t.Fatalf("%+v", s)
	}
}

func l2(l []any) map[string]any { return map[string]any{"args": l} }

func FuzzServerFrom(f *testing.F) {
	f.Add("npx", "-y", "@a/b@1", "https://h.test/x")
	f.Add("docker", "run", "-e", "x")
	f.Add("uvx", "--from", "p==1", "")
	f.Fuzz(func(t *testing.T, cmd, a1, a2, url string) {
		s := ServerFrom("n", map[string]any{
			"command": cmd, "args": []any{a1, a2, "--from"}, "url": url,
			"env": map[string]any{"K": planted}, "headers": map[string]any{"H": planted},
		})
		if s.Package != "" && !pkgRe.MatchString(s.Package) {
			t.Fatalf("bad package %q", s.Package)
		}
		if s.Host != "" && !hostRe.MatchString(s.Host) {
			t.Fatalf("bad host %q", s.Host)
		}
		if strings.Contains(fmt.Sprintf("%+v", s), planted) {
			t.Fatal("leak")
		}
	})
}
