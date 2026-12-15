package report

import (
	"reflect"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestFinish(t *testing.T) {
	r := sampleReport()
	r.Agents[0], r.Agents[2] = r.Agents[2], r.Agents[0] // out of id order
	firstID := r.Agents[0].ID
	got := Finish(r, sampleCatalog())
	if got.Agents[0].ID != "dsc_00000000000000a1" {
		t.Errorf("agents not in id order: first is %s", got.Agents[0].ID)
	}
	if !reflect.DeepEqual(got.Recommendations, Recommend(r, sampleCatalog())) {
		t.Errorf("recommendations %+v differ from Recommend", got.Recommendations)
	}
	if r.Agents[0].ID != firstID || r.Recommendations != nil {
		t.Error("Finish changed its input")
	}
	if got.NotCovered == nil || !reflect.DeepEqual(*got.NotCovered, []string{"gitlab"}) {
		t.Errorf("fresh data changed not_covered: %v", got.NotCovered)
	}
}

func TestFinish_Stale(t *testing.T) {
	r := sampleReport()
	r.Tool.Signatures = "2026-08-16" // 121 days before 2026-12-15
	got := Finish(r, nil)
	if !reflect.DeepEqual(*got.NotCovered, []string{"gitlab", schema.GapSignaturesStale}) {
		t.Errorf("not_covered = %v", *got.NotCovered)
	}
	again := Finish(got, nil)
	if !reflect.DeepEqual(*again.NotCovered, []string{"gitlab", schema.GapSignaturesStale}) {
		t.Errorf("second Finish gave %v, want one stale gap", *again.NotCovered)
	}

	r.Tool.Signatures = "2026-08-17" // 120 days
	if nc := Finish(r, nil).NotCovered; len(*nc) != 1 {
		t.Errorf("120 days gave %v, want no stale gap", *nc)
	}

	r.NotCovered = nil
	r.Tool.Signatures = "2026-08-16"
	if nc := Finish(r, nil).NotCovered; nc == nil || !reflect.DeepEqual(*nc, []string{schema.GapSignaturesStale}) {
		t.Errorf("nil not_covered gave %v", nc)
	}
}

func TestFinish_NoDate(t *testing.T) {
	for name, mod := range map[string]func(*schema.Report){
		"no tool":  func(r *schema.Report) { r.Tool = nil },
		"no date":  func(r *schema.Report) { r.Tool.Signatures = "" },
		"bad date": func(r *schema.Report) { r.Tool.Signatures = "last week" },
	} {
		r := sampleReport()
		r.NotCovered = nil
		mod(r)
		if nc := Finish(r, nil).NotCovered; nc != nil {
			t.Errorf("%s: not_covered = %v, want nil", name, *nc)
		}
	}
}

func TestSignaturesAge(t *testing.T) {
	r := sampleReport()
	if d, ok := signaturesAge(r); !ok || d != 15 {
		t.Errorf("got %d, %v, want 15, true", d, ok)
	}
	r.Tool.Signatures = "2027-01-01"
	if d, ok := signaturesAge(r); !ok || d != 0 {
		t.Errorf("future date gave %d, %v, want 0, true", d, ok)
	}
}
