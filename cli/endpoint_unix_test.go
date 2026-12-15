//go:build unix

package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestEndpoint_PartialExitsFive(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	src := fixtureDir()
	dir := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	managed := filepath.Join(dir, "root", "etc", "claude-code")
	if err := os.Chmod(managed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(managed, 0o755) })

	useEnv(t, linuxFixtureEnv(t, dir))
	now := bundleNow(t)
	code, out, errOut := runAt(now, "endpoint")
	if code != ExitPartial {
		t.Fatalf("exit %d, want %d; stderr %q", code, ExitPartial, errOut)
	}
	if _, refused := schema.ParseReport([]byte(out), now); len(refused) != 0 {
		t.Fatalf("report refused: %+v", refused)
	}
	if !strings.Contains(lastLine(errOut), "read_denied") {
		t.Errorf("summary %q does not name the denied read", lastLine(errOut))
	}
}
