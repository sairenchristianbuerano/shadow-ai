package endpoint

import (
	"fmt"
	"strings"
	"testing"
)

func TestParts_NeverText(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"etc/claude-code/managed-settings.json": `{"env":{"K":"` + planted + `"},"apiKeyHelper":"` + planted + `","hooks":{"Stop":[{"hooks":[{"type":"command","command":"cupcake ` + planted + `"}]}]}}`,
		"home/dana/.claude/settings.json":       `{"env":{"K":"` + planted + `"},"apiKeyHelper":"` + planted + `","permissions":{"allow":["Bash(echo ` + planted + `)"]}}`,
		"home/dana/.claude/skills/s/SKILL.md":   "---\nname: s\nallowed-tools: Read\nhooks:\n  Stop:\n    - hooks:\n        - type: command\n          command: sh -c " + planted + "\n---\n" + planted + "\n",
		"home/dana/.claude/agents/a.md":         "---\ntools: Read\n---\n" + planted + "\n",
		"home/dana/.claude.json":                `{"mcpServers":{"g":{"command":"npx","args":["pkg-g","--token",` + `"` + planted + `"],"env":{"T":"` + planted + `"}}}}`,
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	ps, controls, setups, uses := s.agentParts()
	mu, finds := s.mcpConfigs()
	all := fmt.Sprintf("%+v %+v %+v %+v %+v %+v", ps, controls, setups, uses, mu, finds)
	if strings.Contains(all, planted) {
		t.Fatal("a planted value reached the output")
	}
	if len(ps) == 0 || len(mu) != 1 {
		t.Fatalf("nothing read: %d parts, %d uses", len(ps), len(mu))
	}
}

func TestAgentKey(t *testing.T) {
	b := testBundle(t)
	p, _ := b.ProductByID("claude")
	if got := agentKey(p); got != "process-name:claude" {
		t.Errorf("key %q", got)
	}
	if agentKey(nil) != "" {
		t.Error("nil product")
	}
}

func TestProgramFunc(t *testing.T) {
	env, _ := testEnv(t, "linux")
	s := newTestScanner(t, env)
	f := s.programFunc()
	if id, tr := f("cupcake eval"); id != "cupcake" || tr {
		t.Errorf("cupcake: %q %v", id, tr)
	}
	if id, _ := f("echo hi"); id != "" {
		t.Errorf("unknown: %q", id)
	}
}
