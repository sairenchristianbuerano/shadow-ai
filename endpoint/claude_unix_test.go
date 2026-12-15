//go:build unix

package endpoint

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParts_ControlsNeedEveryManagedSource(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"etc/claude-code/managed-settings.json":        `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"cupcake eval"}]}]},"permissions":{"deny":["WebFetch"]}}`,
		"etc/claude-code/managed-settings.d/10-x.json": `{}`,
	})
	d := filepath.Join(root, "etc", "claude-code", "managed-settings.d")
	if err := os.Chmod(d, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(d, 0o755) })
	s := newTestScanner(t, env)
	s.homes = danaHome()
	_, controls, setups, _ := s.agentParts()
	if len(controls) != 0 {
		t.Errorf("controls %+v", controls)
	}
	if m := setupFor(setups, "claude", ""); m == nil || m.ManagedRead {
		t.Errorf("machine setup %+v", m)
	}
	if n := s.fs.Gaps()["read_denied.managed"]; n != 1 {
		t.Errorf("read_denied.managed = %d", n)
	}
}
