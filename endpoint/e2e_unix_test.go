//go:build unix

package endpoint

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// copyTree copies a fixture folder, keeping the mode of each file.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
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
}

// Every hostile case here is a link, a pipe, a huge file or a deep folder:
// none relies on a read being denied, so it runs as root too.
func TestEndToEnd_Hostile(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "linux"), dir)
	home := filepath.Join(dir, "root", "home", "dana")

	// A link to a file nobody may read.
	secret := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(secret, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	evil := filepath.Join(home, ".claude", "skills", "evil")
	if err := os.MkdirAll(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(evil, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	// A pipe where a settings file should be.
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(settings, 0o644); err != nil {
		t.Fatal(err)
	}
	// A 1 GiB sparse file where the MCP config should be.
	big := filepath.Join(home, ".claude.json")
	if err := os.Remove(big); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(1 << 30); err != nil {
		f.Close()
		t.Skipf("no sparse files here: %v", err)
	}
	f.Close()
	// 100 nested folders.
	deep := filepath.Join(home, ".claude", "skills", "deep")
	for i := 0; i < 100; i++ {
		deep = filepath.Join(deep, "d")
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Skipf("path too long here: %v", err)
	}

	env := fixtureEnv(t, "linux", dir)
	start := time.Now()
	opts := scanOpts(t, env)
	opts.PersonDomain = "corp.test"
	res, err := Scan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("scan took %v", took)
	}
	for _, code := range []string{"skipped_link", "skipped_special_file", "skipped_cap"} {
		if res.Gaps[code] == 0 {
			t.Errorf("gap %q not counted: %v", code, res.Gaps)
		}
	}
	if res.Complete {
		t.Error("a scan that hit a cap is not complete")
	}
}
