package schema

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed testdata/v1 testdata/v2
var goldenFS embed.FS

// GoldenSet returns the golden files of a schema version: the exact bytes
// every collector and receiver of that version compares against. Versions "1"
// and "2" have a set; any other version is an error.
func GoldenSet(version string) (fs.FS, error) {
	switch version {
	case Version1:
		return fs.Sub(goldenFS, "testdata/v1")
	case Version2:
		return fs.Sub(goldenFS, "testdata/v2")
	}
	return nil, fmt.Errorf("schema: no golden set for version %q", version)
}
