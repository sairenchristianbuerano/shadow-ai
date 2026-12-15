package correlate

import (
	"slices"
	"strings"
	"testing"
)

func scopeByPrefix(k string) []scopeValue {
	if p, _, ok := strings.Cut(k, ":"); ok && p == "s" {
		return []scopeValue{{"s", k}}
	}
	return nil
}

func TestGuardedJoinBasics(t *testing.T) {
	// 0 and 1 share a; 1 and 2 share b.
	r := guardedJoin([][]string{{"a"}, {"a", "b"}, {"b"}, {"c"}}, strings.Compare, scopeByPrefix, 20)
	if len(r.comps) != 2 || !slices.Equal(r.comps[0], []int{0, 1, 2}) || !slices.Equal(r.comps[1], []int{3}) {
		t.Fatalf("comps %v", r.comps)
	}
	if r.compOf[2] != 0 || r.compOf[3] != 1 {
		t.Errorf("compOf %v", r.compOf)
	}
}

func TestGuardedJoinCapAndScope(t *testing.T) {
	r := guardedJoin([][]string{{"k"}, {"k"}, {"k"}}, strings.Compare, scopeByPrefix, 2)
	if len(r.comps) != 3 || !r.refused["k"] {
		t.Errorf("cap not applied: %v", r.comps)
	}
	// Two nodes with different scope values sharing key x are not joined.
	r = guardedJoin([][]string{{"s:1", "x"}, {"s:2", "x"}}, strings.Compare, scopeByPrefix, 20)
	if len(r.comps) != 2 || !r.refused["x"] {
		t.Errorf("scope not applied: %v", r.comps)
	}
}
