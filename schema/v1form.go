package schema

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// V1Form turns r, a report as a tool builds it in memory, into the form a
// Console that reads only version 1 takes. It never changes r. r need not be
// valid yet: a machine name is as the operating system gives it, with capitals.
//
// The result holds version 1's report fields and, in order, the agent and lead
// observations that version 1 accepts. Names a version 1 reader keeps in lower
// case are lowered first (the machine, device sources, addresses, the host and
// path of a repo fingerprint, the user of an oauth fingerprint, and the hosts,
// knowledge hosts and image sources in evidence). The tool and run blocks, the
// other blocks and every other kind of observation stay in r.
//
// Each thing left out comes with a Refusal that names a field and a reason and
// never a value. An observation left out has its index in r.Observations. A
// report field left out has Index WholeReport. If the collector or the report
// time would be refused, the result is nil with one refusal. The observation
// list is never nil. The result is not split: a report with more than
// MaxObservations is split when it is sent.
func V1Form(r *Report, now time.Time) (*Report, []Refusal) {
	whole := func(field, reason string) (*Report, []Refusal) {
		return nil, []Refusal{{Index: WholeReport, Field: field, Reason: reason}}
	}
	if r == nil {
		return whole("", ReasonObject)
	}
	if !collectorShape.MatchString(r.Collector) || looksSecret(r.Collector) {
		return whole("collector", ReasonShape)
	}
	if reason := checkTime(r.ReportedAt, now); reason != "" {
		return whole("reported_at", reason)
	}
	out := &Report{
		SchemaVersion: Version1,
		Collector:     r.Collector,
		ReportedAt:    r.ReportedAt,
		Observations:  []Observation{},
	}
	var refused []Refusal
	left := func(field, reason string) {
		refused = append(refused, Refusal{Index: WholeReport, Field: field, Reason: reason})
	}

	if r.Machine != "" {
		if m := strings.ToLower(r.Machine); validDevice(m) {
			out.Machine = m
		} else {
			left("machine", ReasonDevice)
		}
	}
	if r.IntervalSeconds != 0 {
		if r.IntervalSeconds < minIntervalSeconds || r.IntervalSeconds > maxIntervalSeconds {
			left("interval_seconds", ReasonInterval)
		} else {
			out.IntervalSeconds = r.IntervalSeconds
		}
	}
	if r.LagSeconds != nil {
		if lag := *r.LagSeconds; lag < 0 || lag > maxLagSeconds {
			left("lag_seconds", ReasonLag)
		} else {
			out.LagSeconds = &lag
		}
	}
	if len(r.ExpectedMachines) > 0 {
		var kept []string
		dropped := false
		for _, m := range r.ExpectedMachines {
			if m = strings.ToLower(m); validDevice(m) {
				kept = append(kept, m)
			} else {
				dropped = true
			}
		}
		if dropped {
			left("expected_machines", ReasonDevice)
		}
		kept = sortedSet(kept)
		switch {
		case len(kept) > maxExpectedMachines:
			left("expected_machines", ReasonTooMany)
		case len(kept) > 0:
			out.ExpectedMachines = kept
		}
	}
	if r.NotCovered != nil {
		var kept []string
		dropped := false
		for _, gap := range *r.NotCovered {
			if gapShape.MatchString(gap) && !looksSecret(gap) {
				kept = append(kept, gap)
			} else {
				dropped = true
			}
		}
		if dropped {
			left("not_covered", ReasonShape)
		}
		kept = sortedSet(kept)
		switch {
		case len(kept) > maxNotCovered:
			left("not_covered", ReasonTooMany)
		case len(kept) == 0 && len(*r.NotCovered) > 0:
			// Every item was refused. An empty list would clear what the
			// Console holds, so the field goes instead.
		default:
			if kept == nil {
				kept = []string{}
			}
			out.NotCovered = &kept
		}
	}

	for i, obs := range r.Observations {
		if obs.Kind != KindAgent && obs.Kind != KindLead {
			continue
		}
		raw, err := json.Marshal(v1Candidate(obs))
		if err != nil {
			refused = append(refused, Refusal{Index: i, Reason: ReasonObject})
			continue
		}
		parsed, field, reason := parseObservation(raw, out, now)
		if reason != "" {
			refused = append(refused, Refusal{Index: i, Field: field, Reason: reason})
			continue
		}
		out.Observations = append(out.Observations, parsed)
	}
	return out, refused
}

// v1Candidate is a copy of obs in version 1's shape, with the names version 1
// keeps in lower case lowered. It shares nothing with obs.
func v1Candidate(obs Observation) Observation {
	c := Observation{
		SchemaVersion: Version1,
		Kind:          obs.Kind,
		Collector:     obs.Collector,
		Source:        obs.Source,
		ObservedAt:    obs.ObservedAt,
		Layer:         obs.Layer,
		AgentType:     obs.AgentType,
		Name:          obs.Name,
		Fingerprint:   obs.Fingerprint,
		Confidence:    obs.Confidence,
		Person:        strings.ToLower(obs.Person),
	}
	if name := MachineOf(c.Source); name != "" {
		c.Source = "device:" + strings.ToLower(name)
	}
	c.Fingerprint = lowerFingerprint(c.Fingerprint)
	if obs.Evidence != nil {
		c.Evidence = Evidence{}
		for k, v := range obs.Evidence {
			c.Evidence[k] = cloneValue(v)
		}
		kind, _ := c.Evidence["kind"].(string)
		var field string
		switch kind {
		case "network_connection", "agent_card":
			field = "host"
		case "workload":
			field = "source"
		}
		if s, ok := c.Evidence[field].(string); ok && field != "" {
			c.Evidence[field] = strings.ToLower(s)
		}
		if k, ok := c.Evidence["knowledge"]; ok && kind == "platform_record" {
			c.Evidence["knowledge"] = lowerKnowledge(k)
		}
	}
	return c
}

// lowerKnowledge lowers the host of each knowledge source, kind:host. Anything
// else is returned as it is.
func lowerKnowledge(v any) any {
	lower := func(s string) string {
		if kind, host, ok := strings.Cut(s, ":"); ok {
			return kind + ":" + strings.ToLower(host)
		}
		return s
	}
	switch list := v.(type) {
	case []string:
		for i, s := range list {
			list[i] = lower(s)
		}
	case []any:
		for i, e := range list {
			if s, ok := e.(string); ok {
				list[i] = lower(s)
			}
		}
	}
	return v
}

// lowerFingerprint lowers the parts of a fingerprint a version 1 reader keeps
// in lower case: the host and path of a repo, the user of an oauth grant.
func lowerFingerprint(fp string) string {
	if rest, ok := strings.CutPrefix(fp, FingerprintRepo+":"); ok {
		repo, tail, hasTail := strings.Cut(rest, ":")
		if hasTail {
			return FingerprintRepo + ":" + strings.ToLower(repo) + ":" + tail
		}
		return fp
	}
	if strings.HasPrefix(fp, FingerprintOAuth+":") {
		if i := strings.LastIndex(fp, ":"); i >= 0 {
			return fp[:i+1] + strings.ToLower(fp[i+1:])
		}
	}
	return fp
}

// cloneValue copies the values an evidence object may hold.
func cloneValue(v any) any {
	switch t := v.(type) {
	case []string:
		return slices.Clone(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = cloneValue(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = cloneValue(e)
		}
		return out
	}
	return v
}
