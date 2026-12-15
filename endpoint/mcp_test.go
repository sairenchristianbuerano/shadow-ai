package endpoint

import (
	"fmt"
	"strings"
	"testing"
)

const planted = "planted-value-never-printed"

func danaHome() []Home {
	return []Home{{Account: "dana", Path: "/home/dana", Person: true}}
}

func TestMCP_ClaudeJSON(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.claude.json": `{"mcpServers":{"github":{"command":"npx","args":["-y","@modelcontextprotocol/server-github"],"env":{"GITHUB_TOKEN":"` + planted + `"}}},
		  "projects":{"/work/app":{"mcpServers":{"docs":{"url":"https://mcp.acme.test/sse","headers":{"Authorization":"` + planted + `"}}}}}}`,
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	uses, _ := s.mcpConfigs()
	if len(uses) != 2 {
		t.Fatalf("uses %+v", uses)
	}
	byName := map[string]MCPUse{}
	for _, u := range uses {
		byName[u.Server.Name] = u
		if u.Client != "claude" || u.Home == nil || u.Home.Account != "dana" || u.Config != "~/.claude.json" {
			t.Errorf("use %+v", u)
		}
	}
	if byName["github"].Server.Package != "@modelcontextprotocol/server-github" || byName["docs"].Server.Host != "mcp.acme.test" {
		t.Errorf("servers %+v", byName)
	}
	if strings.Contains(fmt.Sprintf("%+v", uses), planted) {
		t.Error("planted value leaked")
	}
}

func TestMCP_CodexTOMLAndGlob(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.codex/config.toml":      "[mcp_servers.x]\ncommand = \"npx\"\nargs = [\"pkg-a\"]\n",
		"home/dana/.codex/work.config.toml": "[mcp_servers.y]\nurl = \"https://y.acme.test/mcp\"\n",
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	uses, _ := s.mcpConfigs()
	if len(uses) != 2 {
		t.Fatalf("uses %+v", uses)
	}
	got := map[string]string{}
	for _, u := range uses {
		got[u.Server.Name] = u.Config
	}
	if got["x"] != "~/.codex/config.toml" || got["y"] != "~/.codex/work.config.toml" {
		t.Errorf("configs %v", got)
	}
}

func TestMCP_ProductServerIsFinding(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.claude.json": `{"mcpServers":{"fetch":{"command":"uvx","args":["mcp-server-fetch"]}}}`,
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	_, finds := s.mcpConfigs()
	if len(finds) != 1 || finds[0].Product.ID != "fetch-mcp-server" {
		t.Fatalf("finds %+v", finds)
	}
	ev := finds[0].Evidence
	if ev["kind"] != "file" || ev["path"] != "~/.claude.json" {
		t.Errorf("evidence %v", ev)
	}
}

func TestMCP_BigClaudeJSON(t *testing.T) {
	env, root := testEnv(t, "linux")
	pad := strings.Repeat("x", 6<<20)
	writeTree(t, root, map[string]string{
		"home/dana/.claude.json": `{"projects":{"/big":{"history":"` + pad + `"}},"mcpServers":{"one":{"command":"npx","args":["pkg-one"]}}}`,
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	uses, _ := s.mcpConfigs()
	if len(uses) != 1 || uses[0].Server.Name != "one" {
		t.Fatalf("uses %+v gaps %v", uses, s.fs.Gaps())
	}
}

func TestMCP_BadNameAndBadFile(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.claude.json":           `{"mcpServers":{"a<b":{"command":"npx"},"ok":{"command":"npx"}}}`,
		"home/dana/.codex/config.toml":     "this is = = not toml [",
		"etc/claude-code/managed-mcp.json": `{"mcpServers":{"corp":{"url":"https://corp.test/mcp"}}}`,
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	uses, _ := s.mcpConfigs()
	names := map[string]bool{}
	for _, u := range uses {
		names[u.Server.Name] = true
	}
	if len(uses) != 2 || !names["ok"] || !names["corp"] {
		t.Fatalf("uses %+v", uses)
	}
	g := s.fs.Gaps()
	if g[GapLabel] != 1 || g[GapUnparsed] != 1 {
		t.Errorf("gaps %v", g)
	}
	for _, u := range uses {
		if u.Server.Name == "corp" && (u.Home != nil || u.Config != "/etc/claude-code/managed-mcp.json") {
			t.Errorf("managed use %+v", u)
		}
	}
}
