package endpoint

import (
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestConfigs(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{"home/dana/.codex/config.toml": "model = \"x\"\n"})
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "/home/dana", Person: true}, {Account: "lee", Path: "/home/lee", Person: true}}
	got := s.configs()
	if len(got) != 1 || got[0].Product.ID != "codex" || got[0].Home.Account != "dana" {
		t.Fatalf("got %+v", got)
	}
	if want := (schema.Evidence{"kind": "file", "path": "~/.codex/config.toml"}); !reflect.DeepEqual(got[0].Evidence, want) {
		t.Fatalf("evidence %v", got[0].Evidence)
	}
}
