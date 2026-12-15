package parts

import "testing"

func tr(b bool) *bool { return &b }

func TestResolve(t *testing.T) {
	user := func(s Settings) Source { return Source{Scope: "user", Settings: s} }
	managed := func(src string, s Settings) Source {
		s.HasPolicy = true
		return Source{Scope: "managed", ManagedSource: src, Settings: s}
	}
	userBash := user(Settings{HasPolicy: true, ShellAnyAllowed: true})

	cases := []struct {
		name string
		in   []Source
		chk  func(Effective) bool
	}{
		{"user allows Bash", []Source{userBash}, func(e Effective) bool { return e.ShellAny && e.PolicyNotVisible }},
		{"managed denies Bash", []Source{userBash, managed("file", Settings{ShellAnyStopped: true})}, func(e Effective) bool { return !e.ShellAny && !e.PolicyNotVisible }},
		{"mdm beats file", []Source{managed("file", Settings{}), managed("mdm", Settings{})}, func(e Effective) bool { return e.ManagedFrom == "mdm" }},
		{"file beats user_policy", []Source{managed("user_policy", Settings{}), managed("file", Settings{})}, func(e Effective) bool { return e.ManagedFrom == "file" }},
		{"user_policy alone", []Source{managed("user_policy", Settings{})}, func(e Effective) bool { return e.ManagedFrom == "user_policy" }},
		{"mdm beats user_policy", []Source{managed("user_policy", Settings{}), managed("mdm", Settings{})}, func(e Effective) bool { return e.ManagedFrom == "mdm" }},
		{"bypass", []Source{user(Settings{HasPolicy: true, DefaultMode: "BypassPermissions"})}, func(e Effective) bool { return e.ApprovalsOff }},
		{"bypass disabled", []Source{user(Settings{HasPolicy: true, DefaultMode: "bypassPermissions"}), managed("file", Settings{DisableBypass: true})}, func(e Effective) bool { return !e.ApprovalsOff }},
		{"managed rules only", []Source{userBash, managed("file", Settings{ManagedRulesOnly: tr(true)})}, func(e Effective) bool { return !e.ShellAny }},
		{"hooks off", []Source{managed("file", Settings{DisableAllHooks: tr(true), Hooks: []Hook{{Event: "Stop"}}})}, func(e Effective) bool { return e.HooksOff && e.UserHooksOff && e.ManagedHooks == nil }},
		{"managed hooks only", []Source{managed("file", Settings{AllowManagedHooksOnly: tr(true), Hooks: []Hook{{Event: "Stop"}}})}, func(e Effective) bool { return !e.HooksOff && e.UserHooksOff && len(e.ManagedHooks) == 1 }},
		{"user hooks off", []Source{user(Settings{HasPolicy: true, DisableAllHooks: tr(true)})}, func(e Effective) bool { return !e.HooksOff && e.UserHooksOff }},
		{"whole tool deny", []Source{managed("mdm", Settings{WholeToolDenies: 1})}, func(e Effective) bool { return e.WholeToolDeny }},
		{"no managed policy", []Source{{Scope: "managed", ManagedSource: "file"}}, func(e Effective) bool { return e.PolicyNotVisible && e.ManagedFrom == "" }},
	}
	for _, c := range cases {
		if e := Resolve(c.in); !c.chk(e) {
			t.Errorf("%s: %+v", c.name, e)
		}
	}
}
