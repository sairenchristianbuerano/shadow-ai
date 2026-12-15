package agent365_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/agent365"
	a3t "github.com/trustabl/shadow-ai/connectors/agent365/agent365test"
	"github.com/trustabl/shadow-ai/connectors/copilotstudio"
	cst "github.com/trustabl/shadow-ai/connectors/copilotstudio/copilotstudiotest"
)

// Both real connectors in one run, each on its own fake: copilot-studio reads
// in phase 1, and agent-365 in phase 2 takes its findings from the run, so the
// HR helper is one record that carries the Copilot Studio platform key.
func TestRunner_Agent365ReadsCopilotStudioFindings(t *testing.T) {
	studio := cst.NewServer(cst.Sample())
	t.Cleanup(studio.Close)
	graph := a3t.NewServer(a3t.Sample())
	t.Cleanup(graph.Close)

	endpoints := studio.Endpoints()
	endpoints["graph"] = graph.URL
	r := &connector.Runner{
		Client:    connectortest.Options(),
		Now:       func() time.Time { return connectortest.Now },
		Endpoints: endpoints,
	}
	results, err := r.Run(context.Background(), []connector.Job{
		{Connector: agent365.New(), Settings: map[string]string{"tenant_id": a3t.SampleTenant}, Credential: map[string]string{"access_token": a3t.SampleToken}},
		{Connector: copilotstudio.New(), Settings: studio.Settings(), Credential: studio.Credential()},
	})
	if err != nil {
		t.Fatal(err)
	}
	a365, cs := results[0], results[1]
	if cs.Phase != 1 || a365.Phase != 2 {
		t.Fatalf("phases: copilot-studio %d, agent-365 %d", cs.Phase, a365.Phase)
	}
	if cs.Output == nil || a365.Output == nil || a365.Problem != nil {
		t.Fatalf("copilot-studio %q %+v, agent-365 %q %+v", cs.Status, cs.Problem, a365.Status, a365.Problem)
	}
	connectortest.Check(t, agent365.New().Info(), a365.Output)

	hrKey := "platform:copilot-studio:" + strings.ToLower(cst.SampleDefaultEnvironment) + "/" + cst.SampleHRHelper
	var hr int
	for _, o := range a365.Output.Observations {
		if o.Fingerprint == hrKey {
			hr++
			if !slices.Contains(o.Keys, hrKey) {
				t.Errorf("keys %v lack %s", o.Keys, hrKey)
			}
		}
	}
	if hr == 0 {
		t.Fatalf("no agent-365 observation carries %s", hrKey)
	}
	for _, g := range a365.Gaps {
		if g.Name == agent365.GapStudioPending {
			t.Errorf("a Copilot Studio agent waits: %v", a365.Gaps)
		}
	}
}
