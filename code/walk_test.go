package code

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func walkAll(t *testing.T, root string, lim Limits) ([]string, walkStats, gaps) {
	t.Helper()
	g := gaps{}
	r := newRepoFS(root, lim, g)
	var got []string
	st, err := r.walk(context.Background(), func(rel string, _ int64) { got = append(got, rel) })
	if err != nil {
		t.Fatal(err)
	}
	return got, st, g
}

func TestWalk_VisitsRegularFilesInOrder(t *testing.T) {
	root := writeRepo(t, map[string]string{"b.py": "", "a/x.py": "", "a/y.txt": ""})
	got, st, _ := walkAll(t, root, DefaultLimits())
	want := []string{"a/x.py", "a/y.txt", "b.py"}
	if !reflect.DeepEqual(got, want) || st.Files != 3 {
		t.Fatalf("got %v files=%d", got, st.Files)
	}
}

func TestWalk_SkipsVendoredAndBuildFolders(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"node_modules/p/package.json": "", ".venv/lib/m.py": "", "vendor/v.go": "",
		"src/a.py": "", ".claude/settings.json": "", ".github/CODEOWNERS": "",
	})
	got, st, g := walkAll(t, root, DefaultLimits())
	want := []string{".claude/settings.json", ".github/CODEOWNERS", "src/a.py"}
	if !reflect.DeepEqual(got, want) || st.SkippedDirs != 3 || len(g) != 0 {
		t.Fatalf("got %v skipped=%d gaps=%v", got, st.SkippedDirs, g.list())
	}
}

func TestWalk_SkipsLinks(t *testing.T) {
	root := writeRepo(t, map[string]string{"real.py": ""})
	other := writeRepo(t, map[string]string{"secret.py": ""})
	if err := os.Symlink(".", filepath.Join(root, "loop")); err != nil {
		t.Skip("symlinks not available")
	}
	if err := os.Symlink(other, filepath.Join(root, "out")); err != nil {
		t.Skip("symlinks not available")
	}
	got, _, g := walkAll(t, root, DefaultLimits())
	if !reflect.DeepEqual(got, []string{"real.py"}) {
		t.Fatalf("got %v", got)
	}
	if !g["skipped_special_file"] {
		t.Fatalf("gaps %v", g.list())
	}
}

func TestWalk_Caps(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 10; i++ {
		files[fmt.Sprintf("f%02d.py", i)] = ""
	}
	lim := DefaultLimits()
	lim.MaxEntries = 3
	got, _, g := walkAll(t, writeRepo(t, files), lim)
	if len(got) > 3 || !g["skipped_cap"] {
		t.Fatalf("got %v gaps %v", got, g.list())
	}

	lim = DefaultLimits()
	lim.MaxDepth = 1
	got, _, g = walkAll(t, writeRepo(t, map[string]string{"a/b/c.py": ""}), lim)
	if len(got) != 0 || !g["skipped_cap"] {
		t.Fatalf("got %v gaps %v", got, g.list())
	}
}

func TestWalk_Deadline(t *testing.T) {
	lim := DefaultLimits()
	lim.Deadline = time.Nanosecond
	g := gaps{}
	r := newRepoFS(writeRepo(t, map[string]string{"a.py": ""}), lim, g)
	time.Sleep(time.Millisecond)
	if _, err := r.walk(context.Background(), func(string, int64) {}); err != nil {
		t.Fatal(err)
	}
	if !g["scan_deadline"] {
		t.Fatalf("gaps %v", g.list())
	}
}

func TestWalk_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := newRepoFS(writeRepo(t, map[string]string{"a.py": ""}), DefaultLimits(), gaps{})
	_, err := r.walk(ctx, func(string, int64) {})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestRead_Limits(t *testing.T) {
	root := writeRepo(t, map[string]string{"ten.txt": "0123456789", "five.txt": "01234", "five2.txt": "56789"})
	g := gaps{}
	r := newRepoFS(root, DefaultLimits(), g)
	if data, ok := r.read("ten.txt", 5); ok || data != nil || !g["skipped_cap"] {
		t.Fatalf("over max: %v %v %v", data, ok, g.list())
	}

	g = gaps{}
	lim := DefaultLimits()
	lim.MaxTotalBytes = 8
	r = newRepoFS(root, lim, g)
	if _, ok := r.read("five.txt", 100); !ok {
		t.Fatal("first read refused")
	}
	if _, ok := r.read("five2.txt", 100); ok || !g["skipped_cap"] {
		t.Fatalf("second read: gaps %v", g.list())
	}

	if err := os.Symlink(filepath.Join(root, "five.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skip("symlinks not available")
	}
	g = gaps{}
	r = newRepoFS(root, DefaultLimits(), g)
	if _, ok := r.read("link.txt", 100); ok || !g["skipped_special_file"] {
		t.Fatalf("link read: gaps %v", g.list())
	}
}
