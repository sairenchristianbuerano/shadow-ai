package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestJSON_SameBytesInAnyOrder(t *testing.T) {
	a, err := JSON(sampleReport())
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	b, err := JSON(shuffled2())
	if err != nil {
		t.Fatalf("JSON shuffled: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Errorf("the same findings in another order gave other bytes")
	}
	again, _ := JSON(sampleReport())
	if !bytes.Equal(a, again) {
		t.Errorf("JSON twice gave other bytes")
	}
}

// shuffled2 is the sample with every list reversed, without the extra setup
// that shuffled adds.
func shuffled2() *schema.Report {
	r := shuffled()
	r.Setups = r.Setups[:0]
	r.Setups = append(r.Setups, sampleReport().Setups...)
	return r
}

func TestJSON_IsCanonical(t *testing.T) {
	r := sampleReport()
	got, err := JSON(r)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	want, err := Sorted(r).Canonical()
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("JSON is not the canonical bytes of the sorted report")
	}
	if bytes.HasSuffix(got, []byte("\n")) {
		t.Errorf("JSON ends with a newline")
	}
	i1 := bytes.Index(got, []byte("dsc_00000000000000a1"))
	i2 := bytes.Index(got, []byte("dsc_00000000000000b2"))
	i3 := bytes.Index(got, []byte("dsc_00000000000000c3"))
	if i1 < 0 || i1 > i2 || i2 > i3 {
		t.Errorf("agents are not in id order (%d, %d, %d)", i1, i2, i3)
	}
}

func TestJSON_EmptyReport(t *testing.T) {
	r := &schema.Report{SchemaVersion: "2", Collector: "discover", ReportedAt: "2026-12-15T09:00:00Z"}
	got, err := JSON(r)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(string(got), `"observations":[]`) {
		t.Errorf("empty report has no empty observations list: %s", got)
	}
}

func TestJSON_NilReport(t *testing.T) {
	if _, err := JSON(nil); err == nil {
		t.Errorf("JSON(nil) gave no error")
	}
}

func TestJSON_KeepsNilVersusEmptyNotCovered(t *testing.T) {
	r := sampleReport()
	r.NotCovered = nil
	got, _ := JSON(r)
	if strings.Contains(string(got), "not_covered") {
		t.Errorf("nil NotCovered wrote a not_covered field")
	}
	empty := []string{}
	r.NotCovered = &empty
	got, _ = JSON(r)
	if !strings.Contains(string(got), `"not_covered":[]`) {
		t.Errorf("empty NotCovered did not write an empty list")
	}
}

func TestJSONV1_KeepsAgentsAndLeads(t *testing.T) {
	r := sampleReport()
	got, refused, err := JSONV1(r, fixedNow)
	if err != nil {
		t.Fatalf("JSONV1: %v", err)
	}
	text := string(got)
	if !strings.Contains(text, `"schema_version":"1"`) {
		t.Errorf("not version 1: %s", text)
	}
	if strings.Contains(text, `"agents"`) {
		t.Errorf("the version 1 form holds an agents block")
	}
	if !strings.Contains(text, `"kind":"lead"`) || !strings.Contains(text, `"name":"Claude Code"`) {
		t.Errorf("agents or leads are missing: %s", text)
	}
	// V1Form leaves the part out without a refusal of its own (it is a kind
	// version 1 does not have), but refuses the cloud agent's new evidence kind.
	if strings.Contains(text, `"kind":"part"`) || strings.Contains(text, "settings.json") {
		t.Errorf("the part observation is in the version 1 form")
	}
	sorted := Sorted(r).Observations
	if len(refused) == 0 {
		t.Errorf("no refusals: the api_record agent should be refused")
	}
	for _, f := range refused {
		if f.Index >= len(sorted) {
			t.Errorf("refusal index %d is outside the sorted observations", f.Index)
		}
	}
	back, again := schema.ParseReportV1(got, fixedNow)
	if len(again) != 0 || back == nil {
		t.Errorf("version 1 bytes do not parse cleanly: %v", again)
	}
}

func TestJSONV1_WholeReportRefused(t *testing.T) {
	r := sampleReport()
	r.Collector = "Bad Collector"
	got, refused, err := JSONV1(r, fixedNow)
	if got != nil || err == nil {
		t.Fatalf("want nil bytes and an error, got %q and %v", got, err)
	}
	if len(refused) != 1 || refused[0].Index != schema.WholeReport {
		t.Errorf("refusals = %v", refused)
	}
	if strings.Contains(err.Error(), "Bad Collector") {
		t.Errorf("the error repeats the refused value: %v", err)
	}
}
