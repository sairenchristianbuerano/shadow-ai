package report

import (
	"slices"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// Finish returns a sorted copy of r with its recommendations set and, when
// the detection data is older than signatures.MaxAgeDays, the
// signatures_stale gap added once to not_covered. Running it on its own
// output gives the same report. The input is not changed.
func Finish(r *schema.Report, catalog []connector.Info) *schema.Report {
	out := Sorted(r)
	if out == nil {
		return nil
	}
	out.Recommendations = Recommend(r, catalog)
	if days, ok := signaturesAge(r); ok && days > signatures.MaxAgeDays {
		var nc []string
		if out.NotCovered != nil {
			nc = *out.NotCovered
		}
		if !slices.Contains(nc, schema.GapSignaturesStale) {
			nc = append(slices.Clone(nc), schema.GapSignaturesStale)
		}
		nc = sortedStrings(nc)
		out.NotCovered = &nc
	}
	return out
}

// signaturesAge returns the whole days between the detection data's date and
// the report time, never below zero. ok is false when there is no tool, no
// date, or either time does not parse.
func signaturesAge(r *schema.Report) (days int, ok bool) {
	if r == nil || r.Tool == nil || r.Tool.Signatures == "" {
		return 0, false
	}
	dated, err := time.Parse("2006-01-02", r.Tool.Signatures)
	if err != nil {
		return 0, false
	}
	at, err := time.Parse(time.RFC3339, r.ReportedAt)
	if err != nil {
		return 0, false
	}
	d := int(at.UTC().Sub(dated) / (24 * time.Hour))
	return max(d, 0), true
}
