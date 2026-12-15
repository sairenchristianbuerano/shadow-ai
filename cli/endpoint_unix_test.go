//go:build unix

package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/report"
	"github.com/trustabl/shadow-ai/report/pushtest"
	"github.com/trustabl/shadow-ai/schema"
)

// partialFixture is a copy of the fixture machine whose managed settings
// folder cannot be read, so a scan of it is partial.
func partialFixture(t *testing.T) string {
	t.Helper()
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
	return dir
}

func TestEndpoint_PartialExitsFive(t *testing.T) {
	useEnv(t, linuxFixtureEnv(t, partialFixture(t)))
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

// A partial scan whose push also failed exits 5: 5 comes before 6.
func TestEndpoint_PartialBeatsAFailedPush(t *testing.T) {
	useEnv(t, linuxFixtureEnv(t, partialFixture(t)))
	now := bundleNow(t)
	t.Setenv(report.TokenVariable, cliToken)
	off := pushtest.New(t, pushtest.Options{Now: func() time.Time { return now }})

	code, out, errOut := runAt(now, "endpoint", "--person-domain", "corp.test", "--push", off.URL)
	if code != ExitPartial {
		t.Fatalf("exit %d, want %d; stderr %q", code, ExitPartial, errOut)
	}
	if out == "" {
		t.Errorf("no report was printed")
	}
	if !strings.Contains(errOut, "412") {
		t.Errorf("stderr does not explain the failed push: %q", errOut)
	}
	if !strings.HasPrefix(lastLine(errOut), "endpoint: ") {
		t.Errorf("last stderr line %q", lastLine(errOut))
	}
}
