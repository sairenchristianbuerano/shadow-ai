package endpoint

import "sort"

// Gap codes the endpoint scanner names in a report's not_covered set, plus
// counters that only reach the stderr summary line. Codes match
// ^[a-z0-9][a-z0-9._-]{0,63}$.
const (
	GapOutside         = "skipped_outside"
	GapUnparsed        = "skipped_unparsed"
	GapLabel           = "skipped_label"
	GapInvalid         = "skipped_invalid"
	GapOtherAccounts   = "other_accounts"
	GapLeadNoPerson    = "lead_without_person"
	GapUnloadedProfile = "registry_unloaded"
	GapServerPolicy    = "server_managed_policy"
)

// WaveTwoGaps returns the codes of what a later release will cover on the
// given OS, sorted. They are always named in not_covered.
func WaveTwoGaps(os string) []string {
	out := []string{
		"jetbrains", "browser_extensions",
		"parts.gemini-cli", "parts.vscode", "parts.cursor", "parts.codex-hooks",
	}
	switch os {
	case "windows":
		out = append(out, "msix", "wsl")
	case "linux":
		out = append(out, "rpm", "snap", "flatpak")
	}
	sort.Strings(out)
	return out
}
