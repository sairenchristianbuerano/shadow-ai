package endpoint

import (
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestExtensions(t *testing.T) {
	env, root := testEnv(t, "darwin")
	writeTree(t, root, map[string]string{
		"Users/dana/.vscode/extensions/anthropic.claude-code-2.0.1-darwin-arm64/": "",
		"Users/dana/.vscode/extensions/acme.other-tool-1.0.0/":                    "",
	})
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "/Users/dana", Person: true}}
	got := s.extensions()
	if len(got) != 1 || got[0].Home == nil {
		t.Fatalf("got %+v", got)
	}
	want := schema.Evidence{"kind": "ide_extension", "extension": "anthropic.claude-code",
		"publisher": "anthropic", "version": "2.0.1", "ide": "vscode"}
	if !reflect.DeepEqual(got[0].Evidence, want) {
		t.Fatalf("evidence %v", got[0].Evidence)
	}
}
