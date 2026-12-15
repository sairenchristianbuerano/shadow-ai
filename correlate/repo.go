package correlate

import (
	"slices"
	"strings"

	"github.com/trustabl/shadow-ai/schema"
)

// held is every key a record holds: its own merge keys, the link keys of its
// members and the merge keys that were refused.
func (bd *building) held(keys []inputKeys, refused map[string]bool) []string {
	held := slices.Clone(bd.own)
	for _, m := range bd.members {
		held = append(held, keys[m].link...)
		for _, k := range keys[m].merge {
			if refused[k] {
				held = append(held, k)
			}
		}
	}
	return sortedSet(held)
}

// repoNamed lists the host/path of the repo-candidate keys among keys.
func repoNamed(keys []string) []string {
	var out []string
	for _, k := range keys {
		if isKeyOf(k, schema.KeyRepoCandidate) {
			out = append(out, strings.TrimPrefix(k, schema.KeyRepo+":"))
		}
	}
	return out
}

// settleOwners gives every record its owner, owner check and repo. Code has
// its own; a record that is not code also learns the repo of the code it is
// linked to, and borrows its owner when it has none.
func settleOwners(bs []*building, inputs []Input, keys []inputKeys, deviceOf []int, devices []device, refused map[string]bool) {
	held := make([]map[string]bool, len(bs))
	heldList := make([][]string, len(bs))
	code := make([]string, len(bs)) // the repo of a code record, else ""
	winner := make([]*ownerClaim, len(bs))
	checked := make([]bool, len(bs))
	for i, bd := range bs {
		held[i] = map[string]bool{}
		heldList[i] = bd.held(keys, refused)
		for _, k := range heldList[i] {
			held[i][k] = true
		}
		for _, k := range bd.own {
			if !isKeyOf(k, schema.KeyRepo) {
				continue
			}
			if fp, ok := schema.ParseFingerprint(k); ok && (code[i] == "" || fp.Repo < code[i]) {
				code[i] = fp.Repo
			}
		}
		if c, ok := bestClaim(claimsOf(bd, inputs, keys, deviceOf, devices)); ok {
			winner[i] = &c
			checked[i] = true
		}
		for _, m := range bd.members {
			if inputs[m].OwnerLooked {
				checked[i] = true
			}
		}
		bd.rec.Repo = code[i]
	}
	var leads []int
	for i, in := range inputs {
		if in.Observation.Kind == schema.KindLead {
			leads = append(leads, i)
		}
	}
	// Decide every record from the code's own owner, never from one that was
	// borrowed.
	ownWinner := slices.Clone(winner)
	ownChecked := slices.Clone(checked)
	for i, bd := range bs {
		if code[i] != "" {
			continue
		}
		var named []string
		for _, m := range bd.members {
			named = append(named, repoNamed(keys[m].link)...)
		}
		repos := slices.Clone(named)
		var linked []ownerClaim
		for j, c := range code {
			if c == "" {
				continue
			}
			shares := slices.ContainsFunc(heldList[j], func(k string) bool { return held[i][k] })
			if !shares && !slices.Contains(named, c) {
				continue
			}
			repos = append(repos, c)
			if ownWinner[j] != nil {
				linked = append(linked, *ownWinner[j])
			}
			if ownChecked[j] {
				checked[i] = true
			}
		}
		for _, l := range leads {
			if slices.ContainsFunc(keys[l].link, func(k string) bool { return held[i][k] }) {
				repos = append(repos, repoNamed(keys[l].link)...)
			}
		}
		if len(repos) > 0 {
			bd.rec.Repo = slices.Min(repos)
		}
		if winner[i] == nil {
			if c, ok := bestClaim(linked); ok {
				winner[i] = &c
			}
		}
	}
	for i, bd := range bs {
		if winner[i] != nil {
			bd.rec.Owner = winner[i].owner()
		}
		bd.rec.OwnerChecked = checked[i]
	}
}
