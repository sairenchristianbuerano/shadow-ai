package parts

import "strings"

// Source is one settings source. Scope is "managed" or "user". ManagedSource
// (for managed sources) is "mdm", "file" or "user_policy".
type Source struct {
	Scope, ManagedSource string
	Settings             Settings
}

// Effective is the combined view of managed and user settings.
type Effective struct {
	ManagedFrom      string // managed source that wins, "" when none holds policy
	ShellAny         bool
	ApprovalsOff     bool
	HooksOff         bool   // managed disableAllHooks
	UserHooksOff     bool   // user, plugin and skill hooks do not run
	ManagedHooks     []Hook // the winning managed source's hooks; nil when HooksOff
	WholeToolDeny    bool
	PolicyNotVisible bool // no local managed source holds policy
}

var managedOrder = []string{"mdm", "file", "user_policy"}

func isTrue(p *bool) bool { return p != nil && *p }

// Resolve combines settings sources. Managed sources are tried in the order
// mdm, file, user_policy and the first that holds policy wins. Single values
// come from the winner, then from the user's settings.
func Resolve(sources []Source) Effective {
	var e Effective
	var winner *Settings
	for _, name := range managedOrder {
		for i := range sources {
			s := &sources[i]
			if s.Scope == "managed" && s.ManagedSource == name && s.Settings.HasPolicy {
				winner = &s.Settings
				e.ManagedFrom = name
				break
			}
		}
		if winner != nil {
			break
		}
	}
	e.PolicyNotVisible = winner == nil

	// Combine the user sources: counts and flags add up, later values replace.
	var user Settings
	for _, s := range sources {
		if s.Scope != "user" {
			continue
		}
		u := s.Settings
		user.ShellAnyAllowed = user.ShellAnyAllowed || u.ShellAnyAllowed
		user.ShellAnyStopped = user.ShellAnyStopped || u.ShellAnyStopped
		if u.DefaultMode != "" {
			user.DefaultMode = u.DefaultMode
		}
		if u.DisableAllHooks != nil {
			user.DisableAllHooks = u.DisableAllHooks
		}
	}

	counted := []Settings{user}
	if winner != nil {
		counted = []Settings{*winner, user}
		if isTrue(winner.ManagedRulesOnly) {
			counted = []Settings{*winner}
		}
	}
	allowed, stopped := false, false
	for _, c := range counted {
		allowed = allowed || c.ShellAnyAllowed
		stopped = stopped || c.ShellAnyStopped
	}
	e.ShellAny = allowed && !stopped

	mode := user.DefaultMode
	if winner != nil && winner.DefaultMode != "" {
		mode = winner.DefaultMode
	}
	e.ApprovalsOff = strings.EqualFold(mode, "bypassPermissions") && (winner == nil || !winner.DisableBypass)

	if winner != nil {
		e.HooksOff = isTrue(winner.DisableAllHooks)
		e.WholeToolDeny = winner.WholeToolDenies > 0
		if !e.HooksOff {
			e.ManagedHooks = winner.Hooks
		}
		e.UserHooksOff = e.HooksOff || isTrue(winner.AllowManagedHooksOnly)
	}
	e.UserHooksOff = e.UserHooksOff || isTrue(user.DisableAllHooks)
	return e
}
