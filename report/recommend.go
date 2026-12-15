package report

import (
	"cmp"
	"slices"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

// maxRecommended is how many connectors one recommendation may list.
const maxRecommended = 64

type column struct {
	name string
	role connector.Role
}

// columns are the result columns that can be recommended, in order.
var columns = []column{
	{"found", connector.RoleFound},
	{"owner", connector.RoleIdentity},
	{"touches", connector.RoleAccess},
	{"risks", connector.RoleRisk},
}

// Recommend says, for each column of the result that is blank for many
// agents, which catalog connectors would fill it. A blank cell is unknown,
// never clean. A column is recommended when at least one agent is blank in
// it and at least a quarter of all agents are. Agents that no entry names
// count in every column. A connector is left out when its source was used in
// this run, and control connectors are never recommended. With no agent at
// all, one found recommendation lists where to look. The input is not
// changed.
func Recommend(r *schema.Report, catalog []connector.Info) []schema.Recommendation {
	if r == nil {
		return nil
	}
	unlisted := len(Unlisted(r))
	total := len(r.Agents) + unlisted
	used := map[string]bool{}
	for _, s := range r.Sources {
		if s.Status == "used" {
			used[s.ID] = true
		}
	}
	counts := map[string]int{}
	for _, a := range r.Agents {
		if a.ThirdPartyOnly {
			counts["found"]++
		}
		if slices.Contains(a.NotChecked, "owner") || (a.Owner != nil && a.Owner.Strength == "weak") {
			counts["owner"]++
		}
		if slices.Contains(a.NotChecked, "touches") {
			counts["touches"]++
		}
		if slices.Contains(a.NotChecked, "risks") {
			counts["risks"]++
		}
	}
	for _, c := range columns {
		counts[c.name] += unlisted
	}
	var out []schema.Recommendation
	for _, c := range columns {
		n := counts[c.name]
		if total == 0 {
			if c.name != "found" {
				continue
			}
		} else if n < 1 || n*4 < total {
			continue
		}
		conns := candidates(catalog, c.role, used)
		if len(conns) == 0 {
			continue
		}
		out = append(out, schema.Recommendation{Column: c.name, Agents: n, Connectors: conns})
	}
	return out
}

// candidates lists the ids of connectors with the role that were not used,
// capped at maxRecommended with free ones kept first, then sorted by id.
func candidates(catalog []connector.Info, role connector.Role, used map[string]bool) []string {
	var list []connector.Info
	for _, info := range catalog {
		if used[info.ID] || !slices.Contains(info.Roles, role) {
			continue
		}
		list = append(list, info)
	}
	slices.SortStableFunc(list, func(a, b connector.Info) int {
		if a.Free != b.Free {
			if a.Free {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if len(list) > maxRecommended {
		list = list[:maxRecommended]
	}
	ids := make([]string, len(list))
	for i, info := range list {
		ids[i] = info.ID
	}
	return sortedStrings(ids)
}
