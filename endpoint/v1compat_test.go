package endpoint

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// Machines move from Trustabl's V1 endpoint collector, which needs osquery,
// to `endpoint --schema 1`. The Console keeps one agent record per
// fingerprint and takes its name, kind, layer and agent type from the
// sightings, so a moved machine keeps its records only if each agent and
// lead found here carries what V1 gives the same tool. These tests check
// that against V1's own output: the endpoint report in the version 1 golden
// set, and testdata/v1-fingerprints.json, every tool fingerprint the V1
// collector writes with the fields its observations carry. A failure means a
// moved machine would show a tool twice: fix the code or the bundle, not
// the data.

// v1Tool is one row of testdata/v1-fingerprints.json.
type v1Tool struct {
	Fingerprint string `json:"fingerprint"`
	Kind        string `json:"kind"`
	Layer       int    `json:"layer"`
	AgentType   string `json:"agent_type"`
	Name        string `json:"name"`
}

// toV1 does what `endpoint --schema 1` does after the scan: it builds the
// report and turns it into the version 1 form, which must refuse nothing.
func toV1(t *testing.T, res *Result, at, now time.Time) *schema.Report {
	t.Helper()
	out, err := BuildReport(res, ReportOptions{
		At: at, Now: now,
		Tool: schema.Tool{Name: "trustabl-discover", Version: "0.0.0-dev"},
	})
	if err != nil {
		t.Fatal(err)
	}
	v1, refused := schema.V1Form(out.Report, now)
	if v1 == nil || len(refused) != 0 {
		t.Fatalf("the version 1 form refused %+v", refused)
	}
	return v1
}

// byFingerprint returns a report's agents and leads by fingerprint. Each
// fingerprint must appear once.
func byFingerprint(t *testing.T, r *schema.Report) map[string]schema.Observation {
	t.Helper()
	m := map[string]schema.Observation{}
	for _, o := range r.Observations {
		if o.Kind != schema.KindAgent && o.Kind != schema.KindLead {
			continue
		}
		if _, dup := m[o.Fingerprint]; dup {
			t.Fatalf("fingerprint %s appears twice", o.Fingerprint)
		}
		m[o.Fingerprint] = o
	}
	return m
}

// field is one value checked against V1's.
type field struct {
	name      string
	got, want any
}

func checkFields(t *testing.T, fingerprint string, fields []field) {
	t.Helper()
	for _, f := range fields {
		if f.got != f.want {
			t.Errorf("%s: %s is %v, V1 gives %v", fingerprint, f.name, f.got, f.want)
		}
	}
}

func TestV1Compat_GoldenEndpointReport(t *testing.T) {
	set, err := schema.GoldenSet(schema.Version1)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(set, "report-endpoint.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden schema.Report
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Observations) == 0 {
		t.Fatal("the golden report holds no observations")
	}
	first := golden.Observations[0]
	for _, o := range golden.Observations {
		if o.Person != first.Person || o.ObservedAt != first.ObservedAt {
			t.Fatalf("golden observations differ in person or time: %+v", o)
		}
	}
	at, err := time.Parse(time.RFC3339, first.ObservedAt)
	if err != nil {
		t.Fatal(err)
	}
	now, err := time.Parse(time.RFC3339, golden.ReportedAt)
	if err != nil {
		t.Fatal(err)
	}

	// The fixture is the machine the golden report describes: macOS, one
	// person, Claude Code as a global npm package and the Grok app.
	env := fixtureEnv(t, "darwin", filepath.Join("testdata", "v1-endpoint"))
	res, err := Scan(context.Background(), Options{
		Bundle: testBundle(t), Env: env, Machine: golden.Machine, Person: first.Person,
	})
	if err != nil {
		t.Fatal(err)
	}
	v1 := toV1(t, res, at, now)
	if v1.Machine != golden.Machine {
		t.Errorf("machine %q, V1 gives %q", v1.Machine, golden.Machine)
	}

	got, want := byFingerprint(t, v1), byFingerprint(t, &golden)
	for fp := range got {
		if _, ok := want[fp]; !ok {
			t.Errorf("%s is not in the V1 report", fp)
		}
	}
	for fp, w := range want {
		g, ok := got[fp]
		if !ok {
			t.Errorf("%s is missing", fp)
			continue
		}
		checkFields(t, fp, []field{
			{"kind", g.Kind, w.Kind},
			{"name", g.Name, w.Name},
			{"layer", g.Layer, w.Layer},
			{"agent_type", g.AgentType, w.AgentType},
			{"confidence", g.Confidence, w.Confidence},
			{"source", g.Source, w.Source},
			{"person", g.Person, w.Person},
			{"evidence kind", g.Evidence["kind"], w.Evidence["kind"]},
		})
	}
}

func TestV1Compat_ToolFingerprints(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "v1-fingerprints.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tools []v1Tool
	if err := json.Unmarshal(data, &tools); err != nil {
		t.Fatal(err)
	}
	if len(tools) == 0 {
		t.Fatal("no tools in the test data")
	}
	b := testBundle(t)
	products := map[string]*signatures.Product{}
	for i := range b.Products {
		products[b.Products[i].ID] = &b.Products[i]
	}

	// One finding for each tool V1 knows, on one machine with one person.
	res := &Result{
		Machine:  Machine{Name: "lp-0142", OS: "darwin", EvidencePath: "/System/Library/CoreServices/SystemVersion.plist"},
		Person:   "dana@corp.test",
		Complete: true,
	}
	for _, tool := range tools {
		id, ok := strings.CutPrefix(tool.Fingerprint, "process:")
		if !ok || products[id] == nil {
			t.Errorf("V1 tool %s is not in the signatures bundle", tool.Fingerprint)
			continue
		}
		res.Findings = append(res.Findings, Finding{
			Product:  products[id],
			Evidence: schema.Evidence{"kind": "process", "process": id},
		})
	}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	got := byFingerprint(t, toV1(t, res, at, at))
	if len(got) != len(tools) {
		t.Errorf("%d agents and leads, want %d", len(got), len(tools))
	}
	for _, tool := range tools {
		g, ok := got[tool.Fingerprint]
		if !ok {
			t.Errorf("%s is missing", tool.Fingerprint)
			continue
		}
		checkFields(t, tool.Fingerprint, []field{
			{"kind", g.Kind, tool.Kind},
			{"name", g.Name, tool.Name},
			{"layer", g.Layer, tool.Layer},
			{"agent_type", g.AgentType, tool.AgentType},
		})
	}
}
