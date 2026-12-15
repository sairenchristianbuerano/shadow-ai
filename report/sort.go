package report

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	"github.com/trustabl/shadow-ai/schema"
)

// Sorted returns a copy of r in a fixed order, so the same findings always
// make the same bytes. It never changes r: every list it reorders is new, and
// so is every pointer outside the observations. Observations are moved but
// never changed inside, and share their keys, evidence and attributes with r,
// because an agent entry names each one by its content hash. A nil r gives
// nil.
func Sorted(r *schema.Report) *schema.Report {
	if r == nil {
		return nil
	}
	out := *r
	out.Observations = sortObservations(r.Observations)
	out.ExpectedMachines = sortedStrings(r.ExpectedMachines)
	if r.NotCovered != nil {
		nc := sortedStrings(*r.NotCovered)
		if nc == nil {
			nc = []string{}
		}
		out.NotCovered = &nc
	}
	if r.LagSeconds != nil {
		v := *r.LagSeconds
		out.LagSeconds = &v
	}
	if r.Tool != nil {
		v := *r.Tool
		out.Tool = &v
	}
	if r.Run != nil {
		v := *r.Run
		out.Run = &v
	}
	out.Sources = nil
	if r.Sources != nil {
		out.Sources = make([]schema.SourceEntry, len(r.Sources))
		for i, s := range r.Sources {
			s.Roles = sortedStrings(s.Roles)
			s.Gaps = sortedStrings(s.Gaps)
			out.Sources[i] = s
		}
		slices.SortStableFunc(out.Sources, func(a, b schema.SourceEntry) int {
			return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.Status, b.Status))
		})
	}
	out.Recommendations = nil
	if r.Recommendations != nil {
		out.Recommendations = make([]schema.Recommendation, len(r.Recommendations))
		for i, rec := range r.Recommendations {
			rec.Connectors = sortedStrings(rec.Connectors)
			out.Recommendations[i] = rec
		}
		slices.SortStableFunc(out.Recommendations, func(a, b schema.Recommendation) int {
			return cmp.Compare(columnRank(a.Column), columnRank(b.Column))
		})
	}
	out.Agents = nil
	if r.Agents != nil {
		out.Agents = make([]schema.Agent, len(r.Agents))
		for i, a := range r.Agents {
			out.Agents[i] = sortedAgent(a)
		}
		slices.SortStableFunc(out.Agents, func(a, b schema.Agent) int { return cmp.Compare(a.ID, b.ID) })
	}
	out.Setups = nil
	if r.Setups != nil {
		out.Setups = make([]schema.Setup, len(r.Setups))
		for i, s := range r.Setups {
			s.Parts = sortedParts(s.Parts)
			out.Setups[i] = s
		}
		slices.SortStableFunc(out.Setups, func(a, b schema.Setup) int {
			return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Client, b.Client))
		})
	}
	return &out
}

// columnRank puts recommendation columns in the order found, owner, touches,
// risks. Any other column goes last.
func columnRank(c string) int {
	switch c {
	case "found":
		return 0
	case "owner":
		return 1
	case "touches":
		return 2
	case "risks":
		return 3
	}
	return 4
}

func sortObservations(list []schema.Observation) []schema.Observation {
	type keyed struct {
		obs   schema.Observation
		bytes []byte
	}
	items := make([]keyed, len(list))
	for i, o := range list {
		b, err := o.Canonical()
		if err != nil {
			b = nil
		}
		items[i] = keyed{o, b}
	}
	slices.SortStableFunc(items, func(a, b keyed) int {
		return cmp.Or(
			cmp.Compare(a.obs.Kind, b.obs.Kind),
			cmp.Compare(a.obs.Source, b.obs.Source),
			cmp.Compare(a.obs.Fingerprint, b.obs.Fingerprint),
			cmp.Compare(a.obs.Connector, b.obs.Connector),
			bytes.Compare(a.bytes, b.bytes),
		)
	})
	out := make([]schema.Observation, len(items))
	for i, it := range items {
		out[i] = it.obs
	}
	return out
}

// sortedStrings returns a sorted copy without duplicates. Nil stays nil and
// an empty list stays empty, so JSON keeps the difference.
func sortedStrings(list []string) []string {
	if list == nil {
		return nil
	}
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

func sortedParts(parts []schema.Part) []schema.Part {
	if parts == nil {
		return nil
	}
	out := make([]schema.Part, len(parts))
	for i, p := range parts {
		p.Tools = sortedStrings(p.Tools)
		p.Flags = sortedStrings(p.Flags)
		out[i] = p
	}
	slices.SortStableFunc(out, func(a, b schema.Part) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Scope, b.Scope),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Plugin, b.Plugin),
			cmp.Compare(strings.Join(a.Tools, ","), strings.Join(b.Tools, ",")),
			cmp.Compare(strings.Join(a.Flags, ","), strings.Join(b.Flags, ",")))
	})
	return out
}

func sortedAgent(a schema.Agent) schema.Agent {
	a.Aliases = sortedStrings(a.Aliases)
	a.Keys = sortedStrings(a.Keys)
	a.Fingerprints = sortedStrings(a.Fingerprints)
	a.Devices = sortedStrings(a.Devices)
	a.NotChecked = sortedStrings(a.NotChecked)
	a.Sources = sortedStrings(a.Sources)
	a.Observations = sortedStrings(a.Observations)
	if a.Owner != nil {
		v := *a.Owner
		a.Owner = &v
	}
	if a.Control != nil {
		v := *a.Control
		a.Control = &v
	}
	if a.Isolation != nil {
		v := *a.Isolation
		a.Isolation = &v
	}
	if a.Score != nil {
		v := *a.Score
		a.Score = &v
	}
	if a.PartsRead != nil {
		v := *a.PartsRead
		a.PartsRead = &v
	}
	a.Factors = slices.Clone(a.Factors)
	if a.Touches != nil {
		a.Touches = slices.Clone(a.Touches)
		slices.SortStableFunc(a.Touches, func(x, y schema.Touch) int {
			return cmp.Or(cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Value, y.Value))
		})
	}
	if a.Risks != nil {
		a.Risks = slices.Clone(a.Risks)
		slices.SortStableFunc(a.Risks, func(x, y schema.Risk) int {
			return cmp.Or(cmp.Compare(x.Signal, y.Signal), cmp.Compare(x.Severity, y.Severity), cmp.Compare(x.Sources, y.Sources))
		})
	}
	a.Parts = sortedParts(a.Parts)
	return a
}
