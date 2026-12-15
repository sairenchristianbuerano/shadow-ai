package detect

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestReadSmallFile_Regular(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readSmallFile(p, 8)
	if err != nil || string(got) != "abc" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestReadSmallFile_TooLarge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, []byte("123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSmallFile(p, 8); !errors.Is(err, errTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSmallFile_Folder(t *testing.T) {
	if _, err := readSmallFile(t.TempDir(), 8); !errors.Is(err, errNotRegular) {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSmallFile_Missing(t *testing.T) {
	_, err := readSmallFile(filepath.Join(t.TempDir(), "none"), 8)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSmallFile_Link(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "t.txt")
	if err := os.WriteFile(target, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "l.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("cannot make a link here")
	}
	if _, err := readSmallFile(link, 8); !errors.Is(err, errNotRegular) {
		t.Fatalf("err = %v", err)
	}
}
