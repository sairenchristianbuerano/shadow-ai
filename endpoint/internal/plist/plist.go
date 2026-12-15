// Package plist parses Apple property lists, in the XML and the binary
// (bplist00) form, into plain Go values. It is built for files that other
// accounts can write: it never panics or hangs, bounds recursion at 64 levels
// and refuses what it does not understand.
package plist

import (
	"bytes"
	"errors"
)

const (
	maxDepth    = 64
	binaryMagic = "bplist00"
)

// Parse reads one property list. Data starting with "bplist00" is binary,
// anything else is XML. Values come back as map[string]any (dict), []any
// (array), string, int64, float64, bool, []byte (data) and time.Time (date).
func Parse(data []byte) (any, error) {
	if bytes.HasPrefix(data, []byte(binaryMagic)) {
		return parseBinary(data)
	}
	return parseXML(data)
}

var errDepth = errors.New("plist: nesting too deep")
