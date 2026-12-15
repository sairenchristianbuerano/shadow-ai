package connector

import "testing"

func TestUntestedLabel(t *testing.T) {
	if UntestedLabel != "Untested, use at your own risk" {
		t.Errorf("label %q", UntestedLabel)
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string]struct {
		tested Tested
		want   string
	}{
		"untested":    {Tested{}, "untested"},
		"developer":   {Tested{Date: "2026-12-20", Tenant: TenantDeveloper}, "live 2026-12-20, developer"},
		"self-hosted": {Tested{Date: "2027-01-05", Tenant: TenantSelfHosted}, "live 2027-01-05, self-hosted"},
	}
	for name, c := range cases {
		if got := c.tested.Describe(); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
