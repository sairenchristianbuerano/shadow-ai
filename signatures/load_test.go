package signatures

import (
	"crypto/sha256"
	"encoding/hex"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEmbedded(t *testing.T) {
	a, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if a.Format != 1 {
		t.Errorf("format %d", a.Format)
	}
	if _, err := time.Parse("2006-01-02", a.Version); err != nil {
		t.Errorf("version %q: %v", a.Version, err)
	}
	b, _ := Embedded()
	if a != b {
		t.Error("Embedded returned two different bundles")
	}
	raw, err := embeddedFile.ReadFile("signatures.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > MaxSize {
		t.Errorf("embedded file is %d bytes", len(raw))
	}
}

// writeBundle writes the embedded bundle with a new version, and a checksum
// list for it, into dir.
func writeBundle(t *testing.T, dir, version, listLine string) string {
	t.Helper()
	raw, err := embeddedFile.ReadFile("signatures.json")
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.Replace(string(raw), `"version": "`+mustEmbedded(t).Version+`"`, `"version": "`+version+`"`, 1))
	path := filepath.Join(dir, "signatures.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if listLine != "none" {
		sum := sha256.Sum256(raw)
		hexSum := hex.EncodeToString(sum[:])
		line := strings.ReplaceAll(listLine, "UPPERSUM", strings.ToUpper(hexSum))
		line = strings.ReplaceAll(line, "SUM", hexSum)
		if err := os.WriteFile(filepath.Join(dir, ChecksumsFile), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func mustEmbedded(t *testing.T) *Bundle {
	t.Helper()
	b, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReadFile_Valid(t *testing.T) {
	// A list written by hand from PowerShell has the hash in capitals.
	for _, line := range []string{"SUM  signatures.json", "SUM *signatures.json", "UPPERSUM  signatures.json"} {
		path := writeBundle(t, t.TempDir(), "2099-01-01", line)
		b, err := ReadFile(path)
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		if b.Version != "2099-01-01" {
			t.Errorf("version %q", b.Version)
		}
	}
}

func TestReadFile_Refuses(t *testing.T) {
	zero := strings.Repeat("0", 64)
	tests := []struct {
		name string
		make func(t *testing.T) string
		want string
	}{
		{"missing file", func(t *testing.T) string { return filepath.Join(t.TempDir(), "nope.json") }, "open"},
		{"no list", func(t *testing.T) string { return writeBundle(t, t.TempDir(), "2099-01-01", "none") }, "checksums.txt"},
		{"no line", func(t *testing.T) string { return writeBundle(t, t.TempDir(), "2099-01-01", "SUM  other.json") }, "no line for signatures.json"},
		{"wrong sum", func(t *testing.T) string { return writeBundle(t, t.TempDir(), "2099-01-01", zero+"  signatures.json") }, "does not match"},
		{"parse failure", func(t *testing.T) string {
			dir := t.TempDir()
			raw := []byte(`{"format":2}`)
			sum := sha256.Sum256(raw)
			os.WriteFile(filepath.Join(dir, "signatures.json"), raw, 0o600)
			os.WriteFile(filepath.Join(dir, ChecksumsFile), []byte(hex.EncodeToString(sum[:])+"  signatures.json\n"), 0o600)
			return filepath.Join(dir, "signatures.json")
		}, "format"},
		{"directory", func(t *testing.T) string { return t.TempDir() }, "not a regular file"},
		{"too large", func(t *testing.T) string {
			dir := t.TempDir()
			p := filepath.Join(dir, "signatures.json")
			os.WriteFile(p, make([]byte, MaxSize+1), 0o600)
			return p
		}, "larger than 4 MiB"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			_, err := ReadFile(c.make(t))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want text %q", err, c.want)
			}
		})
	}
}

func TestAgeAndStale(t *testing.T) {
	b := &Bundle{Version: "2026-01-01", date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	at := func(s string) time.Time {
		x, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if n := b.AgeDays(at("2026-05-01T12:00:00Z")); n != 120 || b.Stale(at("2026-05-01T12:00:00Z")) {
		t.Errorf("age %d, stale %v", n, b.Stale(at("2026-05-01T12:00:00Z")))
	}
	if n := b.AgeDays(at("2026-05-02T00:00:00Z")); n != 121 || !b.Stale(at("2026-05-02T00:00:00Z")) {
		t.Errorf("age %d", n)
	}
	if n := b.AgeDays(at("2025-06-01T00:00:00Z")); n != 0 {
		t.Errorf("age before the version %d, want 0", n)
	}
}

func TestNewerThan(t *testing.T) {
	d := func(s string) *Bundle {
		x, _ := time.Parse("2006-01-02", s)
		return &Bundle{Version: s, date: x}
	}
	if !d("2026-12-16").NewerThan(d("2026-12-15")) {
		t.Error("a later date is newer")
	}
	if d("2026-12-15").NewerThan(d("2026-12-15")) {
		t.Error("an equal date is not newer")
	}
}

func TestNoNetworkImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == "net" || p == "net/http" || p == "os/exec" {
				t.Errorf("%s imports %s", f, p)
			}
		}
	}
}
