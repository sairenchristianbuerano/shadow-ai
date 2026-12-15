package correlate

import (
	"slices"

	"github.com/trustabl/shadow-ai/schema"
)

// maxEntryList is the most items one list of an entry may hold.
const maxEntryList = 1000

// capList gives a sorted copy of s with at most maxEntryList items, or nil for
// an empty list.
func capList(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	out := sortedSet(s)
	if len(out) > maxEntryList {
		out = out[:maxEntryList]
	}
	return out
}

// capKeys is capList that always keeps the primary key, which names the entry.
func capKeys(keys []string, primary string) []string {
	out := sortedSet(keys)
	if len(out) <= maxEntryList {
		return out
	}
	kept := []string{primary}
	for _, k := range out {
		if len(kept) == maxEntryList {
			break
		}
		if k != primary {
			kept = append(kept, k)
		}
	}
	slices.Sort(kept)
	return kept
}

// Fill writes the correlation fields of an agent entry: id, aliases, name,
// agent_type, layer, keys, primary_key, fingerprints, devices, owner or
// unowned, confidence, sources and observations. In not_checked it replaces
// "owner", which it adds when the record has no owner and no source looked,
// and keeps the rest. Lists hold at most 1000 items; keys keep the primary
// key. It writes copies and touches nothing else.
func (r Record) Fill(a *schema.Agent) {
	a.ID = r.ID
	a.Aliases = capList(r.Aliases)
	a.Name = r.Name
	a.AgentType = r.AgentType
	a.Layer = r.Layer
	a.Keys = capKeys(r.Keys, r.PrimaryKey)
	a.PrimaryKey = r.PrimaryKey
	a.Fingerprints = capList(r.Fingerprints)
	a.Devices = capList(r.Devices)
	a.Owner, a.Unowned = nil, false
	if r.Owner != nil {
		o := *r.Owner
		a.Owner = &o
	} else if r.OwnerChecked {
		a.Unowned = true
	}
	var nc []string
	for _, f := range a.NotChecked {
		if f != "owner" {
			nc = append(nc, f)
		}
	}
	if r.Owner == nil && !r.OwnerChecked {
		nc = append(nc, "owner")
	}
	a.NotChecked = sortedSet(nc)
	a.Confidence = r.Confidence
	a.Sources = capList(r.Sources)
	a.Observations = capList(r.Observations)
}
