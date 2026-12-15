package idkit

import (
	"bytes"
	"strings"

	"github.com/trustabl/shadow-ai/connector"
)

// Var is an environment variable that holds a value or, when File is set,
// names a file that holds it.
type Var struct {
	Name string
	File bool
}

// Lookup returns the first value found in vars, trimmed, and the name of the
// variable it came from. A variable that is unset or blank, or names a file
// that cannot be read or is empty, is passed over.
func Lookup(env connector.Env, vars ...Var) (value, from string) {
	for _, v := range vars {
		raw, ok := env.Getenv(v.Name)
		raw = strings.TrimSpace(raw)
		if !ok || raw == "" {
			continue
		}
		if !v.File {
			return raw, v.Name
		}
		if b, err := env.ReadFile(raw); err == nil {
			if b = bytes.TrimSpace(b); len(b) > 0 {
				return string(b), v.Name
			}
		}
	}
	return "", ""
}

// Checked keeps each value that passes its field's check and drops the rest,
// so a value read from a machine is never used unchecked.
func Checked(fields []connector.Field, values map[string]string) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
		v := values[f.Name]
		if v == "" || (f.Check != nil && f.Check(v) != "") {
			continue
		}
		out[f.Name] = v
	}
	return out
}

// Complete reports whether values holds something, and every required field.
func Complete(fields []connector.Field, values map[string]string) bool {
	for _, f := range fields {
		if f.Required && values[f.Name] == "" {
			return false
		}
	}
	return len(values) > 0
}

// FormFields are the fields of the credential form name, or nil.
func FormFields(info connector.Info, name string) []connector.Field {
	for _, form := range info.Spec.Credentials {
		if form.Name == name {
			return form.Fields
		}
	}
	return nil
}

// Found is the Availability of a credential a connector's Detect found itself,
// in a vendor's variables or a CLI's configuration or session, with the
// settings read with it. from names the variable, file or command, never a
// value.
func Found(settings, credential map[string]string, from string) connector.Availability {
	return connector.Availability{Detected: true, Settings: settings, Credential: credential, From: from}
}

// Validate records what a vendor's whoami said of a credential Detect found.
// Accepted, or refused only a permission the whoami needed, the credential is
// validated. Refused, the Availability comes back with the problem, coded
// credential_refused. Any other failure, an unreachable vendor say, leaves it
// unvalidated and is only logged: the pass meets it again and says so.
func Validate(env connector.Env, av connector.Availability, err error) (connector.Availability, error) {
	if err == nil {
		av.Validated = true
		return av, nil
	}
	p := connector.ProblemOf(err)
	switch p.Code {
	case connector.CodeCredentialRefused:
		return av, p
	case connector.CodeMissingPermission:
		av.Validated = true
		return av, nil
	}
	env.Logger().Info("the credential found could not be checked", "from", av.From, "reason", p.Code)
	return av, nil
}
