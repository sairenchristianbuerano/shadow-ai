package detect

import (
	"fmt"
	"io"
	"log/slog"
	"maps"
)

// hidden is what a Secret shows in place of its values.
const hidden = "[hidden]"

// Secret holds credential fields by name. It prints, logs and marshals as
// [hidden], so a stray format verb or log call never shows a value.
type Secret map[string]string

// String hides the values.
func (Secret) String() string { return hidden }

// GoString hides the values.
func (Secret) GoString() string { return hidden }

// Format hides the values for every verb.
func (Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, hidden) }

// LogValue hides the values in structured logs.
func (Secret) LogValue() slog.Value { return slog.StringValue(hidden) }

// MarshalJSON hides the values.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + hidden + `"`), nil }

// Clone returns a plain copy of the fields. The copy is a normal map, so it
// can go where the credential is used.
func (s Secret) Clone() map[string]string { return maps.Clone(s) }
