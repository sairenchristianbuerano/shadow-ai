package code

import "testing"

func TestCodeOwners_OwnerOf(t *testing.T) {
	type q struct {
		path, want string
	}
	for _, tc := range []struct {
		name, file string
		qs         []q
	}{
		{"team last wins none", "* @acme/platform\n/src/agents/ dana@corp.test\n", []q{{"src/agents/support.py", "dana@corp.test"}, {"README.md", ""}}},
		{"team only after", "/src/agents/ dana@corp.test\n* @acme/platform\n", []q{{"agents/review.ts", ""}, {"src/agents/x.py", ""}}},
		{"star ext", "*.py sam@corp.test\n", []q{{"a/b/c.py", "sam@corp.test"}, {"a/b/c.go", ""}}},
		{"docs star", "docs/* dana@corp.test\n", []q{{"docs/a.md", "dana@corp.test"}, {"docs/x/y.md", ""}}},
		{"dir anywhere", "apps/ dana@corp.test\n", []q{{"x/apps/a.go", "dana@corp.test"}, {"apps/a.go", "dana@corp.test"}, {"apps", ""}}},
		{"doublestar", "**/logs Dana@Corp.Test\n", []q{{"x/logs/a", "dana@corp.test"}, {"logs/a", "dana@corp.test"}}},
		{"anchored dir", "/build/logs/ sam@corp.test\n", []q{{"build/logs/x/y", "sam@corp.test"}, {"x/build/logs/y", ""}}},
		{"comments", "# c\n\n  \n*.go dana@corp.test # trailing\n", []q{{"a.go", "dana@corp.test"}}},
		{"sections", "[Section]\n^[Optional][2] @team\n*.go dana@corp.test\n", []q{{"a.go", "dana@corp.test"}, {"b.py", ""}}},
		{"invalid address", "src/ not-an-address @team\n", []q{{"src/a.py", ""}}},
		{"clears", "* dana@corp.test\n/src/\n", []q{{"src/a.py", ""}, {"b.py", "dana@corp.test"}}},
		{"escaped hash", "\\#file dana@corp.test\n", []q{{"#file", "dana@corp.test"}}},
		{"first valid kept", "*.py @team sam@corp.test dana@corp.test\n", []q{{"a.py", "sam@corp.test"}}},
		{"empty", "", []q{{"a.py", ""}}},
		{"crlf", "*.py sam@corp.test\r\n", []q{{"a.py", "sam@corp.test"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := parseCodeOwners([]byte(tc.file))
			for _, x := range tc.qs {
				got, ok := c.ownerOf(x.path)
				if got != x.want || ok != (x.want != "") {
					t.Errorf("ownerOf(%q) = %q, %v; want %q", x.path, got, ok, x.want)
				}
			}
		})
	}
}

func TestCodeOwners_Limits(t *testing.T) {
	long := "*.py "
	for len(long) < 5000 {
		long += "x"
	}
	c := parseCodeOwners([]byte(long + "@corp.test\n"))
	if _, ok := c.ownerOf("a.py"); ok {
		t.Error("overlong line was read")
	}
	var b []byte
	for i := 0; i < 10100; i++ {
		b = append(b, "a.py dana@corp.test\n"...)
	}
	b = append(b, "late.py sam@corp.test\n"...)
	c = parseCodeOwners(b)
	if _, ok := c.ownerOf("late.py"); ok {
		t.Error("rule past the cap was read")
	}
}
