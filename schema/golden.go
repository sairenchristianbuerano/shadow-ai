package schema

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed testdata/v1
var goldenFS embed.FS

// GoldenSet returns the golden files of a schema version: the exact bytes
// every collector and receiver of that version compares against. Only version
// "1" has a set so far; any other version is an error.
func GoldenSet(version string) (fs.FS, error) {
	switch version {
	case Version1:
		return fs.Sub(goldenFS, "testdata/v1")
	}
	return nil, fmt.Errorf("schema: no golden set for version %q", version)
}
