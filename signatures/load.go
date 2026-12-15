package signatures

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Limits and names the loader and the command line share.
const (
	// FormatVersion is the one bundle format this build reads.
	FormatVersion = 1
	// MaxSize is the largest bundle, in bytes, that is read.
	MaxSize = 4 << 20
	// MaxAgeDays is the age past which the data counts as stale.
	MaxAgeDays = 120
	// ChecksumsFile is the list a downloaded bundle is checked against. It
	// sits beside the bundle, in the sha256sum format.
	ChecksumsFile = "checksums.txt"

	maxChecksumsSize = 1 << 20
)

//go:embed signatures.json
var embeddedFile embed.FS

var (
	embeddedOnce   sync.Once
	embeddedBundle *Bundle
	embeddedErr    error
)

// Embedded returns the bundle built into this binary. It parses once and
// returns the same bundle on every call.
func Embedded() (*Bundle, error) {
	embeddedOnce.Do(func() {
		raw, err := embeddedFile.ReadFile("signatures.json")
		if err != nil {
			embeddedErr = fmt.Errorf("signatures: built-in bundle: %w", err)
			return
		}
		embeddedBundle, embeddedErr = Parse(raw)
	})
	return embeddedBundle, embeddedErr
}

// checksumLine is one line of a sha256sum list. The hash may be in capitals,
// as a list written by hand from PowerShell has it.
var checksumLine = regexp.MustCompile(`^([0-9a-fA-F]{64}) [ *](.+)$`)

// ReadFile reads a bundle from path. The file must be a regular file of at
// most MaxSize bytes, and checksums.txt beside it must hold its SHA-256. The
// checksum proves the file is the one that was published; it is not a
// signature.
func ReadFile(path string) (*Bundle, error) {
	fail := func(format string, args ...any) (*Bundle, error) {
		return nil, fmt.Errorf("signatures: %s: %s", path, fmt.Sprintf(format, args...))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("signatures: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("signatures: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fail("not a regular file")
	}
	if info.Size() > MaxSize {
		return fail("larger than 4 MiB")
	}
	raw, err := readAllCapped(f, MaxSize)
	if err != nil {
		return fail("%v", err)
	}
	list, err := readCapped(filepath.Join(filepath.Dir(path), ChecksumsFile), maxChecksumsSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fail("no checksums.txt beside it; download it from the same release")
		}
		return fail("checksums.txt: %v", err)
	}
	want, ok := findChecksum(list, filepath.Base(path))
	if !ok {
		return fail("checksums.txt has no line for %s", filepath.Base(path))
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != want {
		return fail("does not match its checksum in checksums.txt")
	}
	b, err := Parse(raw)
	if err != nil {
		return fail("%v", err)
	}
	return b, nil
}

// readCapped reads a whole file, refusing one past max bytes.
func readCapped(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readAllCapped(f, max)
}

func readAllCapped(r io.Reader, max int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > max {
		return nil, errors.New("larger than its limit")
	}
	return raw, nil
}

func findChecksum(list []byte, name string) (string, bool) {
	start := 0
	for i := 0; i <= len(list); i++ {
		if i < len(list) && list[i] != '\n' {
			continue
		}
		line := string(list[start:i])
		start = i + 1
		if n := len(line); n > 0 && line[n-1] == '\r' {
			line = line[:n-1]
		}
		if m := checksumLine.FindStringSubmatch(line); m != nil && m[2] == name {
			return strings.ToLower(m[1]), true
		}
	}
	return "", false
}

// NewerThan reports whether b has a later version date than o.
func (b *Bundle) NewerThan(o *Bundle) bool { return b.date.After(o.date) }

// AgeDays is the number of whole days from the bundle's date to now, never
// below 0. The caller passes the clock, so tests do not depend on today.
func (b *Bundle) AgeDays(now time.Time) int {
	d := now.UTC().Sub(b.date)
	if d < 0 {
		return 0
	}
	return int(d / (24 * time.Hour))
}

// Stale reports whether the data is older than MaxAgeDays.
func (b *Bundle) Stale(now time.Time) bool { return b.AgeDays(now) > MaxAgeDays }
