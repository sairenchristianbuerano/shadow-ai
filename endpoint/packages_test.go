package endpoint

import (
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestPackages_Npm(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"usr/lib/node_modules/@openai/codex/package.json": `{"version":"0.40.0"}`,
		"usr/lib/node_modules/left-pad/package.json":      `{"version":"1.0.0"}`,
	})
	got := newTestScanner(t, env).packages()
	if len(got) != 1 || got[0].Product.ID != "codex" {
		t.Fatalf("got %+v", got)
	}
	want := schema.Evidence{"kind": "npm_package", "package": "@openai/codex", "version": "0.40.0",
		"path": "/usr/lib/node_modules/@openai/codex"}
	if !reflect.DeepEqual(got[0].Evidence, want) {
		t.Fatalf("evidence %v", got[0].Evidence)
	}
}

func TestPackages_PythonAndPipx(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.local/share/pipx/venvs/aider-chat/pipx_metadata.json": `{"main_package":{"package_version":"0.60.1"}}`,
		"usr/lib/python3/dist-packages/mcp_server_fetch-1.2.0.dist-info/": "",
	})
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "/home/dana", Person: true}}
	got := s.packages()
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	byPkg := map[string]Finding{}
	for _, f := range got {
		byPkg[f.Evidence["package"].(string)] = f
	}
	a := byPkg["aider-chat"]
	if a.Home == nil || a.Home.Account != "dana" || a.Evidence["kind"] != "python_package" ||
		a.Evidence["path"] != "~/.local/share/pipx/venvs/aider-chat" || a.Version != "0.60.1" {
		t.Fatalf("pipx %+v", a)
	}
	f := byPkg["mcp-server-fetch"]
	if f.Version != "1.2.0" || f.Home != nil {
		t.Fatalf("dist-info %+v", f)
	}
}

func TestPackages_Brew(t *testing.T) {
	env, root := testEnv(t, "darwin")
	writeTree(t, root, map[string]string{
		"opt/homebrew/Cellar/claude-code/2.0.1/":  "",
		"opt/homebrew/Cellar/claude-code/2.0.9/":  "",
		"opt/homebrew/Cellar/claude-code/2.0.10/": "",
	})
	got := newTestScanner(t, env).packages()
	if len(got) != 1 || got[0].Version != "2.0.10" {
		t.Fatalf("got %+v", got)
	}
}
