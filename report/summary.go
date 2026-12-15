package report

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// clean replaces every control character with a question mark, so a name
// from a repo or a source cannot move the cursor or recolor the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func bandWord(band string) string {
	switch band {
	case "high":
		return "High"
	case "medium":
		return "Medium"
	case "low":
		return "Low"
	}
	return "Not scored"
}

// Summary prints what the run found and what it could not see: how much was
// read, the agents by band, what was not checked, the sources, the
// connectors that would fill blank columns, and where the files went.
// Missing data is said as missing, never as clean.
func Summary(w io.Writer, r *schema.Report, out Written, catalog []connector.Info) error {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	if r == nil {
		r = &schema.Report{}
	}

	byStatus := map[string][]string{}
	for _, s := range r.Sources {
		byStatus[s.Status] = append(byStatus[s.Status], s.ID)
	}
	used := len(byStatus["used"])
	ran := used + len(byStatus["partial"]) + len(byStatus["failed"])
	switch {
	case ran == 0:
		line("Partial view: no source was read.")
	case used < ran:
		line("Partial view: %d of %d sources read in full.", used, ran)
	}

	days, dated := signaturesAge(r)
	if dated {
		line("Detection data: %s, %d %s old.", clean(r.Tool.Signatures), days, plural(days, "day", "days"))
		if days > signatures.MaxAgeDays {
			line("Warning: the detection data is %d days old. Load a newer bundle with --signatures FILE.", days)
		}
	} else {
		line("Detection data: date unknown.")
	}

	unlisted := len(Unlisted(r))
	total := len(r.Agents) + unlisted
	if total == 0 {
		line("Agents: none found in what was read.")
	} else {
		var high, medium, low, partial, unscored int
		for _, a := range r.Agents {
			switch a.Band {
			case "high":
				high++
			case "medium":
				medium++
			case "low":
				low++
			default:
				unscored++
			}
			if a.ScorePartial {
				partial++
			}
		}
		line("Agents: %d (High %d, Medium %d, Low %d)", total, high, medium, low)
		if partial > 0 {
			line("  Scores shown as \"at least\": %d (some factors not checked)", partial)
		}
		if unscored > 0 {
			line("  Not scored: %d", unscored)
		}
		if unlisted > 0 {
			line("  Low confidence, no id: %d", unlisted)
		}
	}

	notChecked := map[string]int{}
	var unowned, ownerUnknown, weak int
	for _, a := range r.Agents {
		for _, n := range sortedStrings(a.NotChecked) {
			notChecked[n]++
		}
		switch {
		case a.Unowned:
			unowned++
		case a.Owner == nil:
			ownerUnknown++
		case a.Owner.Strength == "weak":
			weak++
		}
	}
	if len(notChecked) > 0 {
		names := make([]string, 0, len(notChecked))
		for n := range notChecked {
			names = append(names, n)
		}
		slices.Sort(names)
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = fmt.Sprintf("%s %d", clean(n), notChecked[n])
		}
		line("Not checked: %s", strings.Join(parts, ", "))
	}
	var owners []string
	if unowned > 0 {
		owners = append(owners, fmt.Sprintf("%d unowned", unowned))
	}
	if ownerUnknown > 0 {
		owners = append(owners, fmt.Sprintf("%d not checked", ownerUnknown))
	}
	if weak > 0 {
		owners = append(owners, fmt.Sprintf("%d suggested only", weak))
	}
	if len(owners) > 0 {
		line("Owners: %s", strings.Join(owners, ", "))
	}

	problems := map[string]string{}
	for _, s := range r.Sources {
		problems[s.ID] = s.Problem
	}
	for _, g := range []struct{ status, label string }{
		{"used", "used"}, {"partial", "partly read"}, {"failed", "failed"},
		{"not_connected", "not connected"}, {"skipped", "skipped"},
	} {
		ids := sortedStrings(byStatus[g.status])
		if len(ids) == 0 {
			continue
		}
		for i, id := range ids {
			ids[i] = clean(id)
			if g.status == "failed" && problems[id] != "" {
				ids[i] += " (" + clean(problems[id]) + ")"
			}
		}
		line("Sources %s: %s", g.label, strings.Join(ids, ", "))
	}

	var untested []string
	for _, s := range r.Sources {
		if s.Tested == "untested" && (s.Status == "used" || s.Status == "partial" || s.Status == "failed") {
			untested = append(untested, clean(s.ID))
		}
	}
	if len(untested) > 0 {
		slices.Sort(untested)
		line("Untested (not yet run against a real account): %s", strings.Join(untested, ", "))
	}

	free := map[string]bool{}
	for _, info := range catalog {
		free[info.ID] = info.Free
	}
	known := func(id string) bool {
		return slices.ContainsFunc(catalog, func(i connector.Info) bool { return i.ID == id })
	}
	for _, rec := range r.Recommendations {
		ids := slices.Clone(rec.Connectors)
		slices.SortStableFunc(ids, func(x, y string) int {
			// Free ones first, then the rest, then ids the catalog does not know.
			rank := func(id string) int {
				switch {
				case !known(id):
					return 2
				case free[id]:
					return 0
				}
				return 1
			}
			return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(x, y))
		})
		names := make([]string, len(ids))
		for i, id := range ids {
			names[i] = clean(id)
			if free[id] {
				names[i] += " (free)"
			}
		}
		if len(names) == 0 {
			continue
		}
		if rec.Column == "found" && total == 0 {
			line("No agents found. To look further, connect: %s", strings.Join(names, ", "))
			continue
		}
		label := clean(rec.Column)
		if label != "" {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		line("%s is blank for %d of %d %s. Connect: %s", label, rec.Agents, total,
			plural(total, "agent", "agents"), strings.Join(names, ", "))
	}

	for _, p := range out.Paths {
		line("Report: %s", clean(p))
	}
	if out.InWorkTree {
		line("Warning: the report folder is inside a git work tree. The report names people and devices: keep it out of commits.")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// Gate prints the result of --fail-on: how many agents met the threshold,
// then one line for each with its score, band and top risk. A partial score
// reads "at least". An agent whose risks were not checked says so, and is
// never shown as having none.
func Gate(w io.Writer, threshold string, met []schema.Agent) error {
	var b strings.Builder
	t := clean(threshold)
	if len(met) == 0 {
		fmt.Fprintf(&b, "Gate --fail-on %s: no agent met it.\n", t)
	} else {
		fmt.Fprintf(&b, "Gate --fail-on %s: %d %s met it.\n", t, len(met), plural(len(met), "agent", "agents"))
	}
	for _, a := range met {
		score := "not scored"
		if a.Score != nil {
			score = fmt.Sprintf("score %d", *a.Score)
			if a.ScorePartial {
				score = fmt.Sprintf("score at least %d", *a.Score)
			}
			score += ", " + bandWord(a.Band)
		}
		var risk string
		switch {
		case len(a.Risks) > 0:
			top := topRisk(a.Risks)
			risk = fmt.Sprintf("top risk: %s, %s", top.Signal, top.Severity)
		case slices.Contains(a.NotChecked, "risks"):
			risk = "risks not checked"
		default:
			risk = "no risks found"
		}
		fmt.Fprintf(&b, "  %s %s (%s): %s; %s\n", clean(a.ID), clean(a.Name), clean(a.AgentType), score, clean(risk))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func topRisk(risks []schema.Risk) schema.Risk {
	rank := func(s string) int {
		i := slices.Index([]string{"critical", "high", "medium", "low"}, s)
		if i < 0 {
			return 4
		}
		return i
	}
	return slices.MinFunc(risks, func(x, y schema.Risk) int {
		return cmp.Or(cmp.Compare(rank(x.Severity), rank(y.Severity)), cmp.Compare(x.Signal, y.Signal))
	})
}
