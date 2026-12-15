package correlate

import (
	"slices"
	"strings"
)

// buildLinks lists every key that two or more records hold without being
// joined by it: their link keys and the merge keys that were refused. A
// record's own merge keys count too, so a key a code record holds as a link
// ties it to the record that holds it as a merge key.
func buildLinks(bs []*building, keys []inputKeys, refused map[string]bool) []Link {
	byKey := map[string][]string{}
	for _, bd := range bs {
		held := bd.held(keys, refused)
		for _, k := range held {
			byKey[k] = append(byKey[k], bd.rec.ID)
		}
	}
	var links []Link
	for k, ids := range byKey {
		if len(ids) < 2 {
			continue
		}
		slices.Sort(ids)
		links = append(links, Link{Key: k, Agents: ids})
	}
	slices.SortFunc(links, func(a, b Link) int { return strings.Compare(a.Key, b.Key) })
	return links
}
