package report

import (
	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

// maxEntryGaps is how many gap names one sources entry keeps.
const maxEntryGaps = 64

// SourceEntry builds the sources block entry for one connector pass. An
// unknown status reads as failed. A problem is kept only when it has one of
// the known codes. Gap names the report would refuse are dropped, and at
// most 64 are kept, first by name. lastOK is when the source was last read
// in full, as an RFC 3339 time from state, or empty; for a source read in
// full in this run, pass this run's time.
func SourceEntry(info connector.Info, res connector.Result, lastOK string) schema.SourceEntry {
	e := schema.SourceEntry{
		ID:     info.ID,
		Roles:  roleNames(info),
		Status: res.Status,
		Tested: info.Tested.Status(),
		LastOK: lastOK,
	}
	switch res.Status {
	case connector.StatusUsed, connector.StatusPartial, connector.StatusFailed, connector.StatusNotConnected:
	default:
		e.Status = connector.StatusFailed
	}
	var names []string
	for _, g := range res.Gaps {
		names = append(names, g.Name)
	}
	if res.Output != nil {
		e.Observations = len(res.Output.Observations)
		for _, g := range res.Output.Gaps {
			names = append(names, g.Name)
		}
	}
	var valid []string
	for _, n := range names {
		if connector.ValidGapName(n) {
			valid = append(valid, n)
		}
	}
	e.Gaps = sortedStrings(valid)
	if len(e.Gaps) > maxEntryGaps {
		e.Gaps = e.Gaps[:maxEntryGaps]
	}
	if res.Problem != nil && connector.IsProblemCode(res.Problem.Code) {
		e.Problem = res.Problem.Code
	}
	return e
}

// SkippedEntry builds the sources block entry for a connector that did not
// run: status skipped, no observations. lastOK is when the source was last
// read in full, as an RFC 3339 time from state, or empty.
func SkippedEntry(info connector.Info, lastOK string) schema.SourceEntry {
	return schema.SourceEntry{
		ID:     info.ID,
		Roles:  roleNames(info),
		Status: "skipped",
		Tested: info.Tested.Status(),
		LastOK: lastOK,
	}
}

func roleNames(info connector.Info) []string {
	roles := make([]string, len(info.Roles))
	for i, r := range info.Roles {
		roles[i] = string(r)
	}
	return sortedStrings(roles)
}
