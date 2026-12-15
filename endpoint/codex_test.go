package endpoint

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func TestParts_Codex(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.codex/config.toml": "approval_policy = \"never\"\nsandbox_mode = \"danger-full-access\"\n",
		"etc/codex/requirements.toml":  "allowed_approval_policies = [\"on-request\"]\n",
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	ps, controls, setups, _ := s.agentParts()

	u := findPart(ps, "part_type", "settings", "client", "codex", "scope", "user")
	if u == nil || u.Attrs["name"] != "config" || !reflect.DeepEqual(u.Attrs["flags"], []string{"approvals_off", "sandbox_off"}) ||
		u.Evidence != "~/.codex/config.toml" {
		t.Fatalf("user part %+v", u)
	}
	m := findPart(ps, "part_type", "settings", "client", "codex", "scope", "managed")
	if m == nil || m.Attrs["name"] != "requirements" || m.Attrs["flags"] != nil || m.Attrs["managed_source"] != "file" ||
		m.Evidence != "/etc/codex/requirements.toml" {
		t.Fatalf("managed part %+v", m)
	}
	d := setupFor(setups, "codex", "dana")
	if d == nil || d.Codex == nil || d.Codex.ApprovalsOff || !d.Codex.SandboxOff || !d.ManagedRead {
		t.Fatalf("setup %+v", d)
	}
	for _, c := range controls {
		if c.Client == "codex" {
			t.Errorf("codex control %+v", c)
		}
	}
}

func TestParts_CodexPlistAndOrder(t *testing.T) {
	env, root := testEnv(t, "darwin")
	cfg := base64.StdEncoding.EncodeToString([]byte("approval_policy = \"never\"\n"))
	req := base64.StdEncoding.EncodeToString([]byte("allowed_sandbox_modes = [\"read-only\"]\n"))
	writeTree(t, root, map[string]string{
		"Library/Managed Preferences/com.openai.codex.plist": `<?xml version="1.0"?><plist version="1.0"><dict>
<key>config_toml_base64</key><string>` + cfg + `</string><key>requirements_toml_base64</key><string>` + req + `</string></dict></plist>`,
		"Users/dana/.codex/config.toml": "approval_policy = \"on-request\"\nsandbox_mode = \"danger-full-access\"\n",
	})
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "/Users/dana", Person: true}}
	ps, _, setups, _ := s.agentParts()
	if findPart(ps, "part_type", "settings", "name", "config", "managed_source", "mdm") == nil ||
		findPart(ps, "part_type", "settings", "name", "requirements", "managed_source", "mdm") == nil {
		t.Fatalf("plist parts missing: %+v", ps)
	}
	d := setupFor(setups, "codex", "dana")
	// The user's config sets approvals first, so the managed default is not used.
	if d == nil || d.Codex.ApprovalsOff || d.Codex.SandboxOff {
		t.Fatalf("setup %+v", d)
	}
	if m := setupFor(setups, "codex", ""); m == nil || !m.Codex.ApprovalsOff {
		t.Fatalf("machine setup %+v", m)
	}
}
