package report

import (
	"bytes"
	"slices"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

// shuffled returns the sample with every list in a different order.
func shuffled() *schema.Report {
	r := sampleReport()
	slices.Reverse(r.Observations)
	slices.Reverse(r.Agents)
	slices.Reverse(r.Sources)
	for i := range r.Agents {
		slices.Reverse(r.Agents[i].NotChecked)
		slices.Reverse(r.Agents[i].Keys)
	}
	for i := range r.Sources {
		slices.Reverse(r.Sources[i].Roles)
	}
	r.Setups = append(r.Setups, schema.Setup{Repo: "github.com/acme/other", Client: "codex"})
	slices.Reverse(r.Setups)
	return r
}

func TestSorted_DoesNotChangeInput(t *testing.T) {
	r := shuffled()
	// The input is its own baseline: its bytes are taken before and after.
	before, err := r.Canonical()
	if err != nil {
		t.Fatalf("canonical before: %v", err)
	}
	out := Sorted(r)
	out.Agents[0].Keys[0] = "changed"
	*out.Agents[0].Score = 1
	*out.NotCovered = append(*out.NotCovered, "x")
	after, err := r.Canonical()
	if err != nil {
		t.Fatalf("canonical after: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("Sorted changed its input")
	}
}

func TestSorted_NilReport(t *testing.T) {
	if Sorted(nil) != nil {
		t.Errorf("Sorted(nil) is not nil")
	}
}

func TestSorted_KeepsContentIDs(t *testing.T) {
	r := shuffled()
	before := slices.Clone(contentIDs(r))
	after := contentIDs(Sorted(r))
	slices.Sort(before)
	slices.Sort(after)
	if !slices.Equal(before, after) {
		t.Errorf("content ids changed:\nbefore %v\nafter  %v", before, after)
	}
	for _, id := range after {
		if id == "" {
			t.Errorf("an observation lost its content id")
		}
	}
}

func TestSorted_Order(t *testing.T) {
	out := Sorted(shuffled())
	if !slices.IsSortedFunc(out.Agents, func(a, b schema.Agent) int { return compareStrings(a.ID, b.ID) }) {
		t.Errorf("agents are not in id order")
	}
	if out.Sources[0].ID != "code" || out.Sources[3].ID != "okta" {
		t.Errorf("sources are not in id order: %v", out.Sources)
	}
	if out.Setups[0].Repo != "github.com/acme/agents" {
		t.Errorf("setups are not in repo order: %v", out.Setups)
	}
	if out.Observations[0].Kind != schema.KindAgent {
		t.Errorf("observations do not start with kind agent: %q", out.Observations[0].Kind)
	}
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
