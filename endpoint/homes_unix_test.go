//go:build unix

package endpoint

import (
	"os"
	"path/filepath"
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
