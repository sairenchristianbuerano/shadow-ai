package fakeorg_test

import (
	"context"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/e2e/fakeorg"
	"github.com/trustabl/shadow-ai/signatures"
)

// byDesign lists the one gap the sample of a connector keeps: Microsoft's own
// agents (and an add-in) in the Agent 365 sample have no Entra agent identity,
// so Graph can name no owner for them. The connector says so with this gap and
// its pass is partial. Nothing else may be missing.
var byDesign = map[string]string{"agent-365": "agents-without-identity"}

// Every connector reads its fake in full and finds something.
func TestOrgReadsInFull(t *testing.T) {
	bundle, err := signatures.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	day, err := time.Parse("2006-01-02", bundle.Version)
	if err != nil {
		t.Fatalf("bundle version %q: %v", bundle.Version, err)
	}
	now := day.AddDate(0, 0, 3)

	org := fakeorg.Start(t, now)
	r := connector.Runner{
		Client:     org.Client,
		Endpoints:  org.Endpoints,
		Hosts:      org.Hosts,
		Signatures: bundle,
		Now:        func() time.Time { return now },
	}
	results, err := r.Run(context.Background(), org.Jobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != len(org.Jobs) {
		t.Fatalf("%d results for %d jobs", len(results), len(org.Jobs))
	}
	for _, res := range results {
		if gap, ok := byDesign[res.ID]; ok && res.Status == connector.StatusPartial && len(res.Gaps) == 1 && res.Gaps[0].Name == gap {
			res.Status = connector.StatusUsed
		}
		if res.Status != connector.StatusUsed || res.Problem != nil {
			t.Errorf("%s: status %q, problem %+v, gaps %v", res.ID, res.Status, res.Problem, res.Gaps)
			continue
		}
		if res.Output == nil || len(res.Output.Observations) == 0 {
			t.Errorf("%s: no observations", res.ID)
			continue
		}
		if res.ID != "fleet" {
			continue
		}
		found := false
		for _, o := range res.Output.Observations {
			if o.Source == "device:sams-macbook-pro.local" {
				found = true
			}
		}
		if !found {
			t.Errorf("fleet: no observation from device:sams-macbook-pro.local")
		}
	}
}
