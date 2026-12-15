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

	// Keys of a node are a set. holders lists the nodes that hold a key.
	holders := map[string][]int{}
	keys := make([][]string, n)
	for i, ks := range keysOf {
		keys[i] = slices.Compact(slices.Sorted(slices.Values(ks)))
		for _, k := range keys[i] {
			holders[k] = append(holders[k], i)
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

	// scopes[root][scope][value] counts the keys of the root's nodes, not
	// refused so far, that hold the value in the scope.
	scopes := make([]map[string]map[string]int, n)
	for i, ks := range keys {
		for _, k := range ks {
			for _, sv := range scopesOf(k) {
				addScope(&scopes[i], sv, 1)
			}
		}
	}

	refused := map[string]bool{}
	gapSet := map[string]bool{}
	for _, k := range order {
		seen := map[int]struct{}{}
		var roots []int
		for _, h := range holders[k] {
			r := find(h)
			if _, ok := seen[r]; ok {
				continue
			}
			seen[r] = struct{}{}
			roots = append(roots, r)
			if len(roots) > limit {
				break
			}
		}
		if len(roots) < 2 {
			continue
		}
		if len(roots) > limit || scopesConflict(roots, scopes) {
			refused[k] = true
			if form, ok := schema.ParseKey(k); ok {
				gapSet[schema.GapKeyConflict(form)] = true
			}
			for _, sv := range scopesOf(k) {
				for _, h := range holders[k] {
					addScope(&scopes[find(h)], sv, -1)
				}
			}
			continue
		}
		slices.Sort(roots)
		acc := scopes[roots[0]]
		for _, r := range roots[1:] {
			parent[r] = roots[0]
			acc = mergeScopes(acc, scopes[r])
			scopes[r] = nil
		}
		scopes[roots[0]] = acc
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

// addScope adds delta to the count of a scope value, dropping a zero count
// and an empty scope.
func addScope(m *map[string]map[string]int, sv scopeValue, delta int) {
	if *m == nil {
		if delta < 0 {
			return
		}
		*m = map[string]map[string]int{}
	}
	byValue := (*m)[sv.scope]
	if byValue == nil {
		if delta < 0 {
			return
		}
		byValue = map[string]int{}
		(*m)[sv.scope] = byValue
	}
	byValue[sv.value] += delta
	if byValue[sv.value] <= 0 {
		delete(byValue, sv.value)
		if len(byValue) == 0 {
			delete(*m, sv.scope)
		}
	}
}

func scopeSize(m map[string]map[string]int) int {
	size := 0
	for _, byValue := range m {
		size += len(byValue)
	}
	return size
}

// mergeScopes adds the counts of the smaller set to the larger and gives the
// larger.
func mergeScopes(a, b map[string]map[string]int) map[string]map[string]int {
	if scopeSize(a) < scopeSize(b) {
		a, b = b, a
	}
	for scope, byValue := range b {
		for value, c := range byValue {
			addScope(&a, scopeValue{scope, value}, c)
		}
	}
	return a
}

// scopesConflict reports whether the roots conflict in one scope: of the
// roots that hold values in it, every one must hold exactly one value and
// the same value.
func scopesConflict(roots []int, scopes []map[string]map[string]int) bool {
	names := map[string]bool{}
	for _, r := range roots {
		for scope := range scopes[r] {
			names[scope] = true
		}
	}
	for scope := range names {
		holding, value, differ := 0, "", false
		for _, r := range roots {
			byValue := scopes[r][scope]
			if len(byValue) == 0 {
				continue
			}
			holding++
			if len(byValue) > 1 {
				differ = true
				continue
			}
			for v := range byValue {
				if holding == 1 {
					value = v
				} else if v != value {
					differ = true
				}
			}
		}
		if holding >= 2 && differ {
			return true
		}
	}
	return false
}
