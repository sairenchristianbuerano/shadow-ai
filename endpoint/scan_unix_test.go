//go:build unix

package endpoint

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScan_HomeLinkRead(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"real/dana/.codex/config.toml": "model = \"x\"\n",
		"home/":                        "",
	})
	if err := os.Symlink(filepath.Join(root, "real", "dana"), filepath.Join(root, "home", "dana")); err != nil {
		t.Fatal(err)
	}
	res, err := Scan(context.Background(), scanOpts(t, env))
	if err != nil {
		t.Fatal(err)
	}
	if !hasFinding(res.Findings, "codex") {
		t.Errorf("findings %+v gaps %v", res.Findings, res.Gaps)
	}
}

func TestScan_OwnerNotLooked(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{"home/dana/.gitconfig": "[user]\n\temail = dana@corp.test\n"})
	p := filepath.Join(root, "home", "dana", ".gitconfig")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(p, 0o644) })
	res, err := Scan(context.Background(), scanOpts(t, env))
	if err != nil {
		t.Fatal(err)
	}
	if res.Homes[0].Owner.OwnerLooked {
		t.Errorf("owner %+v", res.Homes[0].Owner)
	}
}
