package run

import (
	"slices"
	"strings"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// maxParts is how many parts one agent keeps.
const maxParts = 1000

// partsOf is the parts an agent's part observations describe. Identical
// parts count once, and the list is sorted so any order of the same
// observations gives the same bytes.
func partsOf(members []int, observations []schema.Observation) []schema.Part {
	var out []schema.Part
	for _, m := range members {
		o := observations[m]
		if o.Kind != schema.KindPart {
			continue
		}
		p := schema.Part{
			Type:   attrString(o.Attributes, "part_type"),
			Name:   attrString(o.Attributes, "name"),
			Scope:  attrString(o.Attributes, "scope"),
			Plugin: attrString(o.Attributes, "plugin"),
			Tools:  attrSet(o.Attributes, "tools"),
			Flags:  attrSet(o.Attributes, "flags"),
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortFunc(out, comparePart)
	out = slices.CompactFunc(out, func(a, b schema.Part) bool { return comparePart(a, b) == 0 })
	if len(out) > maxParts {
		out = out[:maxParts]
	}
	return out
}

func comparePart(a, b schema.Part) int {
	for _, c := range []int{
		strings.Compare(a.Type, b.Type),
		strings.Compare(a.Scope, b.Scope),
		strings.Compare(a.Name, b.Name),
		strings.Compare(a.Plugin, b.Plugin),
		strings.Compare(strings.Join(a.Tools, "\x00"), strings.Join(b.Tools, "\x00")),
		strings.Compare(strings.Join(a.Flags, "\x00"), strings.Join(b.Flags, "\x00")),
	} {
		if c != 0 {
			return c
		}
	}
	return 0
}

func attrString(a schema.Attributes, key string) string {
	s, _ := a[key].(string)
	return s
}

// attrSet reads a list attribute, as strings or as decoded values, into a
// sorted set.
func attrSet(a schema.Attributes, key string) []string {
	var list []string
	switch v := a[key].(type) {
	case []string:
		list = v
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				list = append(list, s)
			}
		}
	}
	return sortedSet(list)
}

// partsWereRead reports whether a machine scan read in full laid out the
// parts of one of the clients, so an empty list means it found none.
func partsWereRead(b *signatures.Bundle, clients []string, machineRead bool) bool {
	if !machineRead {
		return false
	}
	for _, c := range clients {
		if p, ok := b.ProductByID(c); ok && len(p.Layouts) > 0 {
			return true
		}
	}
	return false
}
