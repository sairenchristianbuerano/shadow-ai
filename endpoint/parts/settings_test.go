package parts

import (
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/endpoint/internal/jsonc"
)

func knowsCupcake(c string) (string, bool) {
	if strings.HasPrefix(c, "cupcake") {
		return "cupcake", true
	}
	return "", false
}

func TestReadSettings(t *testing.T) {
	doc, err := jsonc.Object([]byte(`{"permissions":{"allow":["Bash","Read"],"deny":["WebFetch","Bash(rm *)"],"ask":[],"defaultMode":"acceptEdits"},"disableAllHooks":false,"enabledPlugins":{"lint@acme":true},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"cupcake eval"}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := ReadSettings(doc, knowsCupcake)
	if !s.HasPolicy || s.Rules != (Rules{2, 0, 2}) || !s.ShellAnyAllowed || s.ShellAnyStopped || s.WholeToolDenies != 1 || s.DefaultMode != "acceptEdits" {
		t.Fatalf("%+v", s)
	}
	if s.DisableAllHooks == nil || *s.DisableAllHooks {
		t.Fatalf("disableAllHooks: %v", s.DisableAllHooks)
	}
	if !s.EnabledPlugins["lint@acme"] {
		t.Fatal("plugin")
	}
	want := Hook{Event: "PreToolUse", Handler: "command", Matcher: "Bash", Program: "cupcake", Trustabl: true}
	if len(s.Hooks) != 1 || s.Hooks[0] != want {
		t.Fatalf("%+v", s.Hooks)
	}
}

func TestReadSettings_Flags(t *testing.T) {
	if s := ReadSettings(nil, nil); s.HasPolicy {
		t.Fatal("empty has policy")
	}
	s := ReadSettings(map[string]any{
		"disableAllHooks":                 "true", // a string is not a bool
		"allowManagedHooksOnly":           true,
		"allowManagedPermissionRulesOnly": true,
		"permissions": map[string]any{
			"deny": []any{"Bash(*)", "Edit(*)"}, "disableBypassPermissionsMode": "disable",
		},
	}, nil)
	if s.DisableAllHooks != nil || !*s.AllowManagedHooksOnly || !*s.ManagedRulesOnly || !s.ShellAnyStopped || s.WholeToolDenies != 2 || !s.DisableBypass {
		t.Fatalf("%+v", s)
	}
}
