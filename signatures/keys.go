package signatures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// checkDuplicateKeys refuses a JSON object that repeats a key. encoding/json
// keeps the last value silently, which would drop data from a hand-edited
// bundle.
func checkDuplicateKeys(raw []byte) error {
	type frame struct {
		object  bool
		keys    map[string]bool
		wantKey bool
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	var stack []frame
	valueDone := func() {
		if n := len(stack); n > 0 && stack[n-1].object {
			stack[n-1].wantKey = true
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		delim, isDelim := tok.(json.Delim)
		if n := len(stack); n > 0 && stack[n-1].object && stack[n-1].wantKey {
			if isDelim && delim == '}' {
				stack = stack[:n-1]
				valueDone()
				continue
			}
			key, _ := tok.(string)
			if stack[n-1].keys[key] {
				return fmt.Errorf("duplicate key %q", key)
			}
			stack[n-1].keys[key] = true
			stack[n-1].wantKey = false
			continue
		}
		switch {
		case isDelim && delim == '{':
			stack = append(stack, frame{object: true, keys: map[string]bool{}, wantKey: true})
		case isDelim && delim == '[':
			stack = append(stack, frame{})
		case isDelim:
			stack = stack[:len(stack)-1]
			valueDone()
		default:
			valueDone()
		}
	}
}
