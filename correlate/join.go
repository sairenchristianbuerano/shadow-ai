package correlate

import (
	"slices"
	"sort"

	"github.com/trustabl/shadow-ai/schema"
)

// scopeValue is a value a key holds in an exclusive scope: two records that
// hold different values of one scope are never joined.
type scopeValue struct{ scope, value string }

// joinResult is the outcome of a guarded join.
type joinResult struct {
	comps   [][]int         // each ascending; comps sorted by first member
	compOf  []int           // node index -> index in comps
	refused map[string]bool // keys refused (link only)
	gaps    []string        // sorted set of schema.GapKeyConflict(form of each refused key)
}

// guardedJoin joins nodes that share keys. keysOf[i] holds node i's keys.
// Keys are processed one at a time in the order cmp gives (ties never happen:
// cmp falls back to byte order). scopesOf gives the exclusive scopes of a key
// (none, one or more). limit is the key cap.
//
// For each key: with one component among its holders nothing is done. With
// more than limit components the key is refused. If two of the components
// hold different values in one scope the key is refused; the values of a
// component are those of every key of its members that is not refused so far.
// Otherwise the components are joined.
func guardedJoin(keysOf [][]string, cmp func(a, b string) int, scopesOf func(key string) []scopeValue, limit int) joinResult {
	n := len(keysOf)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}

	// members lists the nodes of each component by its root, so a check
	// reads only the components it is about.
	members := make(map[int][]int, n)
	for i := 0; i < n; i++ {
		members[i] = []int{i}
	}
	holders := map[string][]int{}
	for i, keys := range keysOf {
		for _, k := range keys {
			if !slices.Contains(holders[k], i) {
				holders[k] = append(holders[k], i)
			}
		}
	}
	order := make([]string, 0, len(holders))
	for k := range holders {
		order = append(order, k)
	}
	slices.SortFunc(order, func(a, b string) int {
		if c := cmp(a, b); c != 0 {
			return c
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		return 0
	})

	refused := map[string]bool{}
	gapSet := map[string]bool{}
	for _, k := range order {
		var roots []int
		for _, h := range holders[k] {
			r := find(h)
			if !slices.Contains(roots, r) {
				roots = append(roots, r)
			}
		}
		if len(roots) < 2 {
			continue
		}
		bad := len(roots) > limit
		if !bad {
			bad = scopesConflict(roots, members, keysOf, refused, scopesOf)
		}
		if bad {
			refused[k] = true
			if form, ok := schema.ParseKey(k); ok {
				gapSet[schema.GapKeyConflict(form)] = true
			}
			continue
		}
		slices.Sort(roots)
		for _, r := range roots[1:] {
			parent[r] = roots[0]
			members[roots[0]] = append(members[roots[0]], members[r]...)
			delete(members, r)
		}
	}

	res := joinResult{compOf: make([]int, n), refused: refused}
	byRoot := map[int][]int{}
	for i := 0; i < n; i++ {
		r := find(i)
		byRoot[r] = append(byRoot[r], i)
	}
	for _, members := range byRoot {
		res.comps = append(res.comps, members)
	}
	sort.Slice(res.comps, func(a, b int) bool { return res.comps[a][0] < res.comps[b][0] })
	for ci, members := range res.comps {
		for _, m := range members {
			res.compOf[m] = ci
		}
	}
	for g := range gapSet {
		res.gaps = append(res.gaps, g)
	}
	slices.Sort(res.gaps)
	return res
}

// scopesConflict reports whether two of the roots hold different values in
// one scope.
func scopesConflict(roots []int, members map[int][]int, keysOf [][]string, refused map[string]bool, scopesOf func(string) []scopeValue) bool {
	// values[scope][value] is the set of roots holding it.
	values := map[string]map[string]map[int]bool{}
	for _, r := range roots {
		for _, i := range members[r] {
			for _, k := range keysOf[i] {
				if refused[k] {
					continue
				}
				for _, sv := range scopesOf(k) {
					if values[sv.scope] == nil {
						values[sv.scope] = map[string]map[int]bool{}
					}
					if values[sv.scope][sv.value] == nil {
						values[sv.scope][sv.value] = map[int]bool{}
					}
					values[sv.scope][sv.value][r] = true
				}
			}
		}
	}
	for _, byValue := range values {
		if len(byValue) < 2 {
			continue
		}
		// Two different values: a conflict when held by two different roots.
		var holdersOf [][]int
		for _, rs := range byValue {
			var l []int
			for r := range rs {
				l = append(l, r)
			}
			holdersOf = append(holdersOf, l)
		}
		for a := 0; a < len(holdersOf); a++ {
			for b := a + 1; b < len(holdersOf); b++ {
				for _, ra := range holdersOf[a] {
					for _, rb := range holdersOf[b] {
						if ra != rb {
							return true
						}
					}
				}
			}
		}
	}
	return false
}
