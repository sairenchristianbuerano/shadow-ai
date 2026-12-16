package cli

import (
	"testing"

	"github.com/trustabl/shadow-ai/connector"
)

// The page names where a source's credential goes, but never a local path.
func TestWhereOf(t *testing.T) {
	info := connector.Info{Spec: connector.Spec{AddressSettings: []string{"host", "tenant", "token_file", "region", "url"}}}
	got := whereOf(info, map[string]string{
		"host":       "https://acme.my.salesforce.com/services",
		"tenant":     "corp.test",
		"token_file": `D:\keys\token`,
		"region":     "us-east-1",
		"url":        "https://acme.my.salesforce.com",
	})
	if want := "acme.my.salesforce.com, corp.test, us-east-1"; got != want {
		t.Errorf("whereOf = %q, want %q", got, want)
	}
	if got := whereOf(info, map[string]string{"token_file": "/var/run/secrets/token"}); got != "" {
		t.Errorf("a file path gave %q", got)
	}
	// A value that is not a plain name may hold a secret: a query, a user
	// name, words.
	if got := whereOf(info, map[string]string{"host": "corp.test?key=abc", "tenant": "dana@corp.test", "region": "us east 1"}); got != "" {
		t.Errorf("values that are not plain names gave %q", got)
	}
}

func TestPushHost(t *testing.T) {
	for in, want := range map[string]string{
		"https://console.corp.test/api":     "console.corp.test",
		"http://127.0.0.1:8080":             "127.0.0.1:8080",
		"https://user:pw@console.corp.test": "console.corp.test",
		"not a url":                         "",
	} {
		if got := pushHost(in); got != want {
			t.Errorf("pushHost(%q) = %q, want %q", in, got, want)
		}
	}
}
