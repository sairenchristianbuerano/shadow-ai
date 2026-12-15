package report

import (
	"slices"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestUnlisted(t *testing.T) {
	r := sampleReport()
	got := Unlisted(r)
	if len(got) != 1 || r.Observations[got[0]].Name != "Helper" {
		t.Fatalf("Unlisted = %v, want only the Helper agent", got)
	}

	// Name every agent observation: none is left over.
	full := sampleReport()
	var ids []string
	for i, id := range contentIDs(full) {
		if full.Observations[i].Kind == schema.KindAgent {
			ids = append(ids, id)
		}
	}
	full.Agents[0].Observations = ids
	if got := Unlisted(full); len(got) != 0 {
		t.Errorf("Unlisted = %v, want none", got)
	}
}

func TestUnlisted_LeadsAndPartsNeverCount(t *testing.T) {
	r := sampleReport()
	for _, i := range Unlisted(r) {
		if k := r.Observations[i].Kind; k != schema.KindAgent {
			t.Errorf("observation %d of kind %q counted", i, k)
		}
	}
	r.Agents = nil
	got := Unlisted(r)
	if len(got) != 4 || !slices.IsSorted(got) {
		t.Errorf("with no agent entries Unlisted = %v, want the four agent observations in order", got)
	}
}

func TestUnlisted_NilReport(t *testing.T) {
	if got := Unlisted(nil); got != nil {
		t.Errorf("Unlisted(nil) = %v", got)
	}
}
