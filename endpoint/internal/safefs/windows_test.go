//go:build windows

package safefs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAttrError(t *testing.T) {
	for _, c := range []struct {
		name string
		attr uint32
		want error
	}{
		{"plain", 0x20, nil},
		{"reparse", attrReparse, errLink},
		{"offline", attrOffline, errPlaceholder},
		{"recall open", attrRecallOpen, errPlaceholder},
		{"recall data", attrRecallData, errPlaceholder},
		{"reparse and recall", attrReparse | attrRecallData, errPlaceholder},
	} {
		if got := attrError(c.attr); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestJunctionBelowHome(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "elsewhere", "settings.json"), []byte("{}"))
	if err := os.MkdirAll(filepath.Join(root, "C", "Users", "dana"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "C", "Users", "dana", ".claude")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, filepath.Join(root, "elsewhere")).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction: %v %s", err, out)
	}
	r := newR(root, Limits{})
	r.Account("dana", "C:/Users/dana")
	if _, err := r.ReadFile("C:/Users/dana/.claude/settings.json", "config"); !errors.Is(err, ErrSkipped) {
		t.Fatalf("ReadFile: %v", err)
	}
	if _, err := r.ReadDir("C:/Users/dana/.claude", "config"); !errors.Is(err, ErrSkipped) {
		t.Fatalf("ReadDir: %v", err)
	}
	if r.Gaps()[GapLink] != 2 {
		t.Fatalf("gaps %v", r.Gaps())
	}
}

func TestDirectoryNamedLikeFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "C", "Users", "dana", "settings.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newR(root, Limits{})
	r.Account("dana", "C:/Users/dana")
	if _, err := r.ReadFile("C:/Users/dana/settings.json", "config"); !errors.Is(err, ErrSkipped) {
		t.Fatalf("ReadFile: %v", err)
	}
	g := r.Gaps()
	if g["skipped_special_file"] != 1 || g["read_denied.config"] != 0 {
		t.Fatalf("gaps %v", g)
	}
}
