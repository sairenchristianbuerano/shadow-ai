package fleet

import (
	"strings"
	"testing"
)

const fleetctlOutput = `contexts:
  default:
    address: https://fleet.corp.test
    custom-headers:
      X-Test: a
    email: dana@corp.test
    rootca: ""
    tls-skip-verify: false
    token: abc+/=
    url-prefix: ""
`

var configCases = []struct {
	name string
	in   string
	want map[string]fleetContext
}{
	{"fleetctl output", fleetctlOutput, map[string]fleetContext{
		"default": {"https://fleet.corp.test", "abc+/=", ""},
	}},
	{"double quoted", "contexts:\n  default:\n    address: \"https://fleet.corp.test\"\n    token: \"a\\\"b\"\n", map[string]fleetContext{
		"default": {"https://fleet.corp.test", `a"b`, ""},
	}},
	{"single quoted", "contexts:\n  default:\n    address: 'https://fleet.corp.test'\n    token: 'it''s'\n", map[string]fleetContext{
		"default": {"https://fleet.corp.test", "it's", ""},
	}},
	{"trailing comment", "contexts:\n  default:\n    address: https://fleet.corp.test # note\n    token: abc\n", map[string]fleetContext{
		"default": {"https://fleet.corp.test", "abc", ""},
	}},
	{"null and tilde", "contexts:\n  default:\n    address: null\n    token: ~\n    url-prefix: null\n", map[string]fleetContext{
		"default": {},
	}},
	{"crlf and bom", "\xef\xbb\xbfcontexts:\r\n  default:\r\n    address: https://fleet.corp.test\r\n    token: abc\r\n", map[string]fleetContext{
		"default": {"https://fleet.corp.test", "abc", ""},
	}},
	{"two contexts", "contexts:\n  default:\n    address: https://a.corp.test\n    token: one\n  prod:\n    address: https://b.corp.test\n    token: two\n    url-prefix: /fleet\n", map[string]fleetContext{
		"default": {"https://a.corp.test", "one", ""},
		"prod":    {"https://b.corp.test", "two", "/fleet"},
	}},
	{"tab line skipped", "contexts:\n  default:\n    address: https://fleet.corp.test\n\ttoken: abc\n", map[string]fleetContext{
		"default": {"https://fleet.corp.test", "", ""},
	}},
	{"comments and blanks", "# fleetctl\n\ncontexts:\n  # main\n  default:\n\n    token: abc\n", map[string]fleetContext{
		"default": {"", "abc", ""},
	}},
	{"other top level key ends contexts", "contexts:\n  default:\n    token: abc\nother:\n  extra:\n    token: nope\n", map[string]fleetContext{
		"default": {"", "abc", ""},
	}},
	{"escaped newline refused", "contexts:\n  default:\n    token: \"a\\nb\"\n", map[string]fleetContext{
		"default": {},
	}},
	{"no contexts", "address: https://fleet.corp.test\n", nil},
	{"empty", "", nil},
	{"too big", "contexts:\n  default:\n    token: " + strings.Repeat("a", 65<<10) + "\n", nil},
}

func TestParseConfig(t *testing.T) {
	for _, tc := range configCases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseConfig([]byte(tc.in))
			if len(got) != len(tc.want) {
				t.Fatalf("got %d contexts (%v), want %d", len(got), got, len(tc.want))
			}
			for name, want := range tc.want {
				if got[name] != want {
					t.Errorf("context %q = %+v, want %+v", name, got[name], want)
				}
			}
		})
	}
}

func FuzzParseConfig(f *testing.F) {
	for _, tc := range configCases {
		f.Add([]byte(tc.in))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for name, c := range parseConfig(data) {
			for _, v := range []string{name, c.Address, c.Token, c.URLPrefix} {
				if strings.ContainsAny(v, "\r\n") {
					t.Fatalf("value %q holds a line break", v)
				}
			}
		}
	})
}

func TestJoinBase(t *testing.T) {
	for _, tc := range []struct{ address, prefix, want string }{
		{"https://fleet.corp.test/", "", "https://fleet.corp.test"},
		{"https://fleet.corp.test", "", "https://fleet.corp.test"},
		{"https://fleet.corp.test/", "fleet/", "https://fleet.corp.test/fleet"},
		{"https://fleet.corp.test", "/fleet", "https://fleet.corp.test/fleet"},
		{"https://fleet.corp.test", "/a/b/", "https://fleet.corp.test/a/b"},
	} {
		if got := joinBase(tc.address, tc.prefix); got != tc.want {
			t.Errorf("joinBase(%q, %q) = %q, want %q", tc.address, tc.prefix, got, tc.want)
		}
	}
}
