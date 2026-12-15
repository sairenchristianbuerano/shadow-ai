package jcs

import (
	"bytes"
	"encoding/json"
	"errors"
)

// CardPayload is what A2A signs for an Agent Card (8.4): the card without its
// signatures, with empty strings, lists and objects and nulls left out at any depth,
// as A2A's reference SDK leaves them out before it signs, in RFC 8785 form. A card
// served with an empty value its signer left out reads the same as one without it.
func CardPayload(card []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(card))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	doc, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("an agent card is a JSON object")
	}
	delete(doc, "signatures")
	cleaned, _ := withoutEmpty(doc)
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return nil, err
	}
	return Canonical(raw)
}

// withoutEmpty is v without empty strings, lists and objects or nulls, and whether
// anything of v is left.
func withoutEmpty(v any) (any, bool) {
	switch t := v.(type) {
	case nil:
		return nil, false
	case string:
		return t, t != ""
	case []any:
		out := make([]any, 0, len(t))
		for _, e := range t {
			if c, ok := withoutEmpty(e); ok {
				out = append(out, c)
			}
		}
		return out, len(out) > 0
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			if c, ok := withoutEmpty(e); ok {
				out[k] = c
			}
		}
		return out, len(out) > 0
	}
	return v, true
}
