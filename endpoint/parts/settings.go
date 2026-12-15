package parts

import (
	"strings"

	"github.com/trustabl/shadow-ai/endpoint/internal/jsonc"
)

func decodeObject(data []byte) (map[string]any, error) { return jsonc.Object(data) }

// Rules counts permission entries.
type Rules struct{ Allow, Ask, Deny int }

// Settings is what one settings source declares. Values are as written there.
type Settings struct {
	HasPolicy             bool // at least one top-level key
	Rules                 Rules
	DefaultMode           string // as written
	DisableBypass         bool   // permissions.disableBypassPermissionsMode == "disable"
	DisableAllHooks       *bool
	AllowManagedHooksOnly *bool
	ManagedRulesOnly      *bool           // allowManagedPermissionRulesOnly
	ShellAnyAllowed       bool            // an allow entry is exactly "Bash" or "Bash(*)"
	ShellAnyStopped       bool            // a deny or ask entry is exactly "Bash" or "Bash(*)"
	WholeToolDenies       int             // deny entries without "(", or ending in "(*)"
	EnabledPlugins        map[string]bool // "plugin@marketplace"
	Hooks                 []Hook
}

func boolPtr(v any) *bool {
	if b, ok := v.(bool); ok {
		return &b
	}
	return nil
}

// ReadSettings reads one decoded settings document. Flags must be real
// booleans; a string "true" is not one.
func ReadSettings(doc map[string]any, program ProgramFunc) Settings {
	var s Settings
	if len(doc) == 0 {
		return s
	}
	s.HasPolicy = true
	if p := asMap(doc["permissions"]); p != nil {
		allow, ask, deny := stringList(p["allow"]), stringList(p["ask"]), stringList(p["deny"])
		s.Rules = Rules{Allow: len(allow), Ask: len(ask), Deny: len(deny)}
		for _, e := range allow {
			if isShellAny(e) {
				s.ShellAnyAllowed = true
			}
		}
		for _, e := range append(append([]string{}, deny...), ask...) {
			if isShellAny(e) {
				s.ShellAnyStopped = true
			}
		}
		for _, e := range deny {
			e = strings.TrimSpace(e)
			if !strings.Contains(e, "(") || strings.HasSuffix(e, "(*)") {
				s.WholeToolDenies++
			}
		}
		s.DefaultMode = strings.TrimSpace(str(p["defaultMode"]))
		s.DisableBypass = str(p["disableBypassPermissionsMode"]) == "disable"
	}
	s.DisableAllHooks = boolPtr(doc["disableAllHooks"])
	s.AllowManagedHooksOnly = boolPtr(doc["allowManagedHooksOnly"])
	s.ManagedRulesOnly = boolPtr(doc["allowManagedPermissionRulesOnly"])
	if ep := asMap(doc["enabledPlugins"]); ep != nil {
		s.EnabledPlugins = map[string]bool{}
		for k, v := range ep {
			if b, ok := v.(bool); ok {
				s.EnabledPlugins[k] = b
			}
		}
	}
	s.Hooks = ReadHooks(doc["hooks"], program)
	return s
}
