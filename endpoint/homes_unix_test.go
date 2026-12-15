//go:build unix

package endpoint

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomes_UnreadableHomeLeftOut(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{"home/dana/": "", "home/lee/": ""})
	lee := filepath.Join(root, "home", "lee")
	if err := os.Chmod(lee, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(lee, 0o755) })
	s := newTestScanner(t, env)
	homes, _, _ := listHomes(env, s.fs)
	if len(homes) != 1 || homes[0].Account != "dana" {
		t.Fatalf("homes %v", accounts(homes))
	}
	if n := s.fs.Gaps()["read_denied.home"]; n != 1 {
		t.Errorf("read_denied.home = %d", n)
	}
}

// Some systems make /home a link to another folder (/home -> var/home).
func TestHomes_HomesFolderIsLink(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{"var/home/dana/.codex/config.toml": "model = \"x\"\n"})
	if err := os.Symlink("var/home", filepath.Join(root, "home")); err != nil {
		t.Fatal(err)
	}
	env.Processes = func() ([]Process, error) {
		return []Process{{Name: "codex", Path: "/var/home/dana/.local/bin/codex"}}, nil
	}
	res, err := Scan(context.Background(), scanOpts(t, env))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Homes) != 1 || res.Homes[0].Path != "/var/home/dana" {
		t.Fatalf("homes %+v gaps %v", res.Homes, res.Gaps)
	}
	var config, proc bool
	for _, f := range res.Findings {
		if f.Product == nil || f.Product.ID != "codex" {
			continue
		}
		p, _ := f.Evidence["path"].(string)
		switch f.Evidence["kind"] {
		case "process":
			proc = f.Home != nil && f.Home.Account == "dana" && strings.HasPrefix(p, "~/")
		case "file":
			config = f.Home != nil && f.Home.Account == "dana"
		}
	}
	if !config || !proc {
		t.Errorf("config found %v, process in the home %v: %+v", config, proc, res.Findings)
	}
}
