package endpoint

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

const timeLayout = "2006-01-02T15:04:05Z"

// maxFitRounds bounds the remove-and-retry loop.
const maxFitRounds = 32

// fit runs one observation through the schema inside a minimal report. A
// refused optional field is removed and the check retried; a refused
// required field refuses the whole observation. It returns the observation
// that passed, how many fields it removed, and false when it was refused.
func fit(o schema.Observation, machine string, now time.Time) (schema.Observation, int, bool) {
	o = cloneObservation(o)
	removed := 0
	for round := 0; round < maxFitRounds; round++ {
		ref, refused := probeObservation(o, machine, now)
		if !refused {
			return o, removed, true
		}
		if !removeField(&o, ref) {
			return o, removed, false
		}
		removed++
	}
	return o, removed, false
}

// probeObservation returns the refusal of o, if any. A whole-report or block
// refusal comes back as one with an empty field, which cannot be removed.
func probeObservation(o schema.Observation, machine string, now time.Time) (schema.Refusal, bool) {
	rep := schema.Report{
		SchemaVersion: schema.Version2,
		Collector:     o.Collector,
		ReportedAt:    now.UTC().Format(timeLayout),
		Machine:       machine,
		Observations:  []schema.Observation{o},
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return schema.Refusal{Index: schema.WholeReport}, true
	}
	_, refusals := schema.ParseReport(raw, now)
	if len(refusals) == 0 {
		return schema.Refusal{}, false
	}
	r := refusals[0]
	if r.Index != 0 || r.Block != "" {
		return schema.Refusal{Index: schema.WholeReport}, true
	}
	return r, true
}

// removeField drops the field a refusal names when it is optional. It
// returns false when the field is required, is absent already, or cannot be
// named.
func removeField(o *schema.Observation, r schema.Refusal) bool {
	if r.Index != 0 || r.Field == "" {
		return false
	}
	top, rest, _ := strings.Cut(r.Field, ".")
	inner, _, _ := strings.Cut(rest, ".")
	switch top {
	case "evidence":
		if inner == "" || inner == "kind" {
			return false
		}
		if _, ok := o.Evidence[inner]; !ok {
			return false
		}
		delete(o.Evidence, inner)
	case "attributes":
		if inner == "" {
			return false
		}
		if _, ok := o.Attributes[inner]; !ok {
			return false
		}
		delete(o.Attributes, inner)
	case "keys":
		if len(o.Keys) == 0 {
			return false
		}
		var keep []string
		for _, k := range o.Keys {
			if _, ok := schema.ParseKey(k); ok {
				keep = append(keep, k)
			}
		}
		if len(keep) == len(o.Keys) {
			keep = nil
		}
		o.Keys = keep
	case "person":
		if o.Kind == schema.KindLead || o.Person == "" {
			return false
		}
		o.Person = ""
	default:
		return false
	}
	return true
}

func cloneObservation(o schema.Observation) schema.Observation {
	if o.Evidence != nil {
		ev := make(schema.Evidence, len(o.Evidence))
		for k, v := range o.Evidence {
			ev[k] = v
		}
		o.Evidence = ev
	}
	if o.Attributes != nil {
		at := make(schema.Attributes, len(o.Attributes))
		for k, v := range o.Attributes {
			at[k] = v
		}
		o.Attributes = at
	}
	o.Keys = append([]string(nil), o.Keys...)
	if len(o.Keys) == 0 {
		o.Keys = nil
	}
	return o
}
