//go:build unix

package endpoint

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

// A package installed from a folder (or by npm link) is a link in the
// global node_modules. It is found by its own name, and the link is never
// followed, so its version is not read.
func TestPackages_NpmLinkedPackage(t *testing.T) {
	env, root := testEnv(t, "linux")
	mods := "home/dana/.nvm/versions/node/v22.1.0/lib/node_modules"
	writeTree(t, root, map[string]string{
		"home/dana/.nemoclaw/source/package.json": `{"version":"0.3.0"}`,
		"home/dana/src/codex/package.json":        `{"version":"0.40.0"}`,
		mods + "/@openai/":                        "",
	})
	if err := os.Symlink("../../../../../../.nemoclaw/source", filepath.Join(root, mods, "nemoclaw")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../../../../../src/codex", filepath.Join(root, mods, "@openai", "codex")); err != nil {
		t.Fatal(err)
	}
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "/home/dana", Person: true}}
	got := map[string]schema.Evidence{}
	for _, f := range s.packages() {
		got[f.Product.ID] = f.Evidence
	}
	want := map[string]schema.Evidence{
		"nemoclaw": {"kind": "npm_package", "package": "nemoclaw",
			"path": "~/.nvm/versions/node/v22.1.0/lib/node_modules/nemoclaw"},
		"codex": {"kind": "npm_package", "package": "@openai/codex",
			"path": "~/.nvm/versions/node/v22.1.0/lib/node_modules/@openai/codex"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

// A linked scope folder cannot be listed without following it, so it is
// skipped and counted.
func TestPackages_NpmLinkedScopeCounted(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"usr/lib/node_modules/":        "",
		"opt/scope/codex/package.json": `{"version":"0.40.0"}`,
	})
	if err := os.Symlink("../../../opt/scope", filepath.Join(root, "usr/lib/node_modules/@openai")); err != nil {
		t.Fatal(err)
	}
	s := newTestScanner(t, env)
	if got := s.packages(); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	if n := s.fs.Gaps()["skipped_link"]; n != 1 {
		t.Fatalf("skipped_link = %d", n)
	}
}
