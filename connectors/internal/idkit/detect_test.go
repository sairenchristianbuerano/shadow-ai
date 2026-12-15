package idkit

import (
	"path/filepath"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
)

func TestLookup(t *testing.T) {
	keyFile := filepath.Join("home", "dana", "key.txt")
	empty := filepath.Join("home", "dana", "empty.txt")
	env := connectortest.FakeEnv{
		Vars: map[string]string{
			"FIRST": "  one  ", "SECOND": "two", "BLANK": "   ",
			"FILE_VAR": keyFile, "EMPTY_FILE_VAR": empty, "MISSING_FILE_VAR": filepath.Join("home", "nope"),
		},
		Files: map[string][]byte{keyFile: []byte("\nfile-value\n"), empty: []byte("  \n")},
	}.Env()

	if v, from := Lookup(env, Var{Name: "FIRST"}, Var{Name: "SECOND"}); v != "one" || from != "FIRST" {
		t.Errorf("plain variable: %q %q", v, from)
	}
	if v, from := Lookup(env, Var{Name: "UNSET"}, Var{Name: "BLANK"}, Var{Name: "SECOND"}); v != "two" || from != "SECOND" {
		t.Errorf("unset and blank passed over: %q %q", v, from)
	}
	if v, from := Lookup(env, Var{Name: "FILE_VAR", File: true}); v != "file-value" || from != "FILE_VAR" {
		t.Errorf("file variable: %q %q", v, from)
	}
	if v, from := Lookup(env, Var{Name: "MISSING_FILE_VAR", File: true}, Var{Name: "EMPTY_FILE_VAR", File: true}, Var{Name: "SECOND"}); v != "two" || from != "SECOND" {
		t.Errorf("unreadable and empty files passed over: %q %q", v, from)
	}
	if v, from := Lookup(env, Var{Name: "NOPE"}); v != "" || from != "" {
		t.Errorf("nothing found: %q %q", v, from)
	}
}

func TestCheckedAndComplete(t *testing.T) {
	fields := []connector.Field{
		{Name: "org_url", Required: true, Check: func(v string) string {
			if v != "https://acme.okta.com" {
				return "not an org url"
			}
			return ""
		}},
		{Name: "api_token", Required: true},
		{Name: "note"},
	}
	got := Checked(fields, map[string]string{"org_url": "nonsense", "api_token": "fake-token-1", "other": "x"})
	if len(got) != 1 || got["api_token"] != "fake-token-1" {
		t.Errorf("Checked = %v", got)
	}
	if Complete(fields, got) {
		t.Error("Complete should need every required field")
	}
	full := Checked(fields, map[string]string{"org_url": "https://acme.okta.com", "api_token": "fake-token-1"})
	if !Complete(fields, full) {
		t.Errorf("Complete(%v) = false", full)
	}
	if Complete(nil, nil) {
		t.Error("Complete needs something in values")
	}
}

func TestFormFieldsAndFound(t *testing.T) {
	info := connector.Info{Spec: connector.Spec{Credentials: []connector.CredentialForm{
		{Name: "api_token", Fields: []connector.Field{{Name: "api_token", Required: true}}},
	}}}
	if f := FormFields(info, "api_token"); len(f) != 1 || f[0].Name != "api_token" {
		t.Errorf("FormFields = %v", f)
	}
	if f := FormFields(info, "other"); f != nil {
		t.Errorf("FormFields(other) = %v", f)
	}
	av := Found(map[string]string{"org_url": "u"}, map[string]string{"api_token": "t"}, "OKTA_CLIENT_TOKEN")
	if !av.Detected || av.Validated || av.From != "OKTA_CLIENT_TOKEN" || av.Settings["org_url"] != "u" || av.Credential["api_token"] != "t" {
		t.Errorf("Found = %+v", av)
	}
}

func TestValidate(t *testing.T) {
	env := connectortest.FakeEnv{}.Env()
	base := Found(nil, map[string]string{"api_token": "t"}, "OKTA_CLIENT_TOKEN")

	av, err := Validate(env, base, nil)
	if err != nil || !av.Validated {
		t.Errorf("nil error: %+v %v", av, err)
	}

	av, err = Validate(env, base, &connector.APIError{Status: 401})
	p, ok := err.(*connector.Problem)
	if !ok || p.Code != connector.CodeCredentialRefused {
		t.Fatalf("401 error = %v", err)
	}
	if av.Validated || !av.Detected || av.From != "OKTA_CLIENT_TOKEN" {
		t.Errorf("401 availability = %+v", av)
	}

	av, err = Validate(env, base, &connector.APIError{Status: 403})
	if err != nil || !av.Validated {
		t.Errorf("403: %+v %v", av, err)
	}

	for name, in := range map[string]error{
		"500":   &connector.APIError{Status: 500},
		"plain": errString("unreachable"),
	} {
		av, err = Validate(env, base, in)
		if err != nil || av.Validated || !av.Detected {
			t.Errorf("%s: %+v %v", name, av, err)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
