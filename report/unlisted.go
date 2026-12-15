package report

import (
	"slices"

	"github.com/trustabl/shadow-ai/schema"
)

// contentIDs returns the content hash of each observation, or "" when it
// cannot be computed.
func contentIDs(r *schema.Report) []string {
	ids := make([]string, len(r.Observations))
	for i, o := range r.Observations {
		ids[i] = contentID(o)
	}
	return ids
}

func contentID(o schema.Observation) (id string) {
	defer func() {
		if recover() != nil {
			id = ""
		}
	}()
	return o.ContentSHA256()
}

// Unlisted returns, in ascending order, the indexes of the agent
// observations that no agent entry names. Such agents had weak keys only or
// every key refused. Callers show them and never drop them. An agent entry
// with over 1000 observations is capped by the schema, so its extra members
// can show here: shown twice, never lost. Leads and parts never count.
func Unlisted(r *schema.Report) []int {
	if r == nil {
		return nil
	}
	named := map[string]bool{}
	for _, a := range r.Agents {
		for _, id := range a.Observations {
			named[id] = true
		}
	}
	var out []int
	for i, id := range contentIDs(r) {
		if r.Observations[i].Kind != schema.KindAgent {
			continue
		}
		if id == "" || !named[id] {
			out = append(out, i)
		}
	}
	slices.Sort(out)
	return out
}
