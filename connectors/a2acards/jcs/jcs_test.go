package jcs

import (
	"testing"
)

// The A2A specification's own canonical example (8.4.1).
func TestCanonical_TheSpecificationsExample(t *testing.T) {
	in := `{
	  "name": "Example Agent", "description": "An example agent that echoes messages.", "version": "1.0.0",
	  "supportedInterfaces": [{"url": "https://example.com/a2a/v1", "protocolBinding": "JSONRPC", "protocolVersion": "1.0"}],
	  "capabilities": {"streaming": false, "pushNotifications": false},
	  "defaultInputModes": ["text/plain"], "defaultOutputModes": ["text/plain"],
	  "skills": [{"id": "echo", "name": "Echo", "description": "Echoes the input.", "tags": ["echo"]}]
	}`
	want := `{"capabilities":{"pushNotifications":false,"streaming":false},"defaultInputModes":["text/plain"],"defaultOutputModes":["text/plain"],"description":"An example agent that echoes messages.","name":"Example Agent","skills":[{"description":"Echoes the input.","id":"echo","name":"Echo","tags":["echo"]}],"supportedInterfaces":[{"protocolBinding":"JSONRPC","protocolVersion":"1.0","url":"https://example.com/a2a/v1"}],"version":"1.0.0"}`
	got, err := Canonical([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Numbers as ECMAScript writes them, strings with only the escapes RFC 8785 allows,
// and members by UTF-16 code units (RFC 8785, 3.2.3's example puts "\ud83d\ude00"
// before "\ufb33", which a sort by code point would not).
func TestCanonical_NumbersStringsAndOrder(t *testing.T) {
	for in, want := range map[string]string{
		`1e21`:                          `1e+21`,
		`1E-7`:                          `1e-7`,
		`-0`:                            `0`,
		`0.000001`:                      `0.000001`,
		`[1.50, 100]`:                   `[1.5,100]`,
		`"<\u0041\n\u001f\u2028>"`:      "\"<A\\n\\u001f\u2028>\"",
		`{"\ufb33":1,"\ud83d\ude00":2}`: "{\"\U0001F600\":2,\"\ufb33\":1}",
	} {
		got, err := Canonical([]byte(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if string(got) != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

// What A2A signs leaves out the signatures, and empty strings, lists, objects and nulls
// at any depth, as A2A's reference SDK does; false and zero stay.
func TestCardPayload_LeavesOutSignaturesAndEmptyValues(t *testing.T) {
	in := `{"name":"A","description":"","signatures":[{"protected":"x"}],"skills":[],` +
		`"capabilities":{"streaming":false,"extensions":[]},"securitySchemes":{"corp":{"oauth2SecurityScheme":{"flows":{}}}},` +
		`"provider":null,"version":"1","n":0}`
	got, err := CardPayload([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"capabilities":{"streaming":false},"n":0,"name":"A","version":"1"}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if _, err = CardPayload([]byte(`["not","a","card"]`)); err == nil {
		t.Error("a list is not a card")
	}
}
