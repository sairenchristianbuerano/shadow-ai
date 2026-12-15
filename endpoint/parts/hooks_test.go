package parts

import (
	"fmt"
	"strings"
	"testing"
)

func TestHooks_CommandNeverKept(t *testing.T) {
	var seen string
	program := func(c string) (string, bool) { seen = c; return "", false }
	v := map[string]any{"PreToolUse": []any{map[string]any{"hooks": []any{
		map[string]any{"type": "command", "command": "run " + planted, "args": []any{"a"}},
		map[string]any{"type": "http", "url": "https://x.test/" + planted},
		map[string]any{"type": "weird"},
	}}}}
	hooks := ReadHooks(v, program)
	if !strings.Contains(seen, planted) || !strings.HasSuffix(seen, " a") {
		t.Fatalf("program saw %q", seen)
	}
	if len(hooks) != 2 || hooks[0].Program != "other" || hooks[1].Handler != "http" || hooks[1].Program != "" {
		t.Fatalf("%+v", hooks)
	}
	if strings.Contains(fmt.Sprintf("%+v", hooks), planted) {
		t.Fatal("command kept")
	}
}

func TestReadHooksFile(t *testing.T) {
	hooks, err := ReadHooksFile([]byte(`{"hooks":{"Stop":[{"hooks":[{"type":"prompt"}]}]}}`), nil)
	if err != nil || len(hooks) != 1 || hooks[0].Event != "Stop" || hooks[0].Handler != "prompt" {
		t.Fatalf("%+v %v", hooks, err)
	}
	if _, err := ReadHooksFile([]byte(`[`), nil); err == nil {
		t.Fatal("want error")
	}
}
