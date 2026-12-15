package code

import (
	"github.com/trustabl/shadow-ai/signatures"
	"os"
	"path/filepath"
	"testing"
)

// writeRepo creates files (slash paths) under a new temp dir and returns it.
func writeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// embeddedBundle returns the real signatures bundle or fails the test.
func embeddedBundle(t *testing.T) *signatures.Bundle {
	t.Helper()
	b, err := signatures.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return b
}
