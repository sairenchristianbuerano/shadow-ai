package run

import (
	"context"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/schema"
)

// agentObs is one valid agent observation for a fake connector to return.
func agentObs(id string) schema.Observation {
	return schema.Observation{
		Kind: schema.KindAgent, Source: "platform:acme", ObservedAt: "2026-01-15T09:00:00Z",
		Layer: 3, AgentType: "builder_agent", Name: "Expense helper",
		Fingerprint: "platform:acme:" + id, Confidence: 90,
		Evidence: schema.Evidence{"kind": "platform_record", "platform": "acme", "agent_id": id},
		Role:     schema.RoleFound,
	}
}

// pass runs one limited fake through a runner with a long limit of its own.
func pass(t *testing.T, f *connectortest.Fake, d time.Duration) connector.Result {
	t.Helper()
	runner := connector.Runner{Timeout: time.Hour, Client: connectortest.Options(), Now: func() time.Time { return connectortest.Now }}
	res, err := runner.Run(context.Background(), []connector.Job{{Connector: limit(f, d)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 {
		t.Fatalf("results = %d", len(res))
	}
	return res[0]
}

func hasGap(res connector.Result, name, reason string) bool {
	for _, g := range res.Gaps {
		if g.Name == name && g.Reason == reason {
			return true
		}
	}
	return false
}

func TestLimit_ErrorAfterLimit(t *testing.T) {
	f := connectortest.NewFake("acme")
	f.SyncFunc = func(ctx context.Context, _ connector.Input) (*connector.Output, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	res := pass(t, f, 20*time.Millisecond)
	if res.Status != connector.StatusFailed || res.Problem == nil ||
		res.Problem.Code != connector.CodeTimeout || res.Problem.Message != "the pass ran out of time" {
		t.Fatalf("status %q problem %+v", res.Status, res.Problem)
	}
}

func TestLimit_PartialAfterLimit(t *testing.T) {
	f := connectortest.NewFake("acme")
	f.SyncFunc = func(ctx context.Context, _ connector.Input) (*connector.Output, error) {
		<-ctx.Done()
		return &connector.Output{Read: 2, Observations: []schema.Observation{agentObs("agt-1")}}, nil
	}
	res := pass(t, f, 20*time.Millisecond)
	if res.Status != connector.StatusPartial || !hasGap(res, "pass-timeout", connector.CodeTimeout) {
		t.Fatalf("status %q gaps %+v", res.Status, res.Gaps)
	}
}

func TestLimit_NothingReadAfterLimit(t *testing.T) {
	f := connectortest.NewFake("acme")
	f.SyncFunc = func(ctx context.Context, _ connector.Input) (*connector.Output, error) {
		<-ctx.Done()
		return &connector.Output{}, nil
	}
	res := pass(t, f, 20*time.Millisecond)
	if res.Status != connector.StatusFailed || res.Problem == nil ||
		res.Problem.Code != connector.CodeTimeout ||
		res.Problem.Message != "the pass ran out of time before anything was read" {
		t.Fatalf("status %q problem %+v", res.Status, res.Problem)
	}
}

func TestLimit_InTime(t *testing.T) {
	f := connectortest.NewFake("acme")
	f.SyncFunc = func(context.Context, connector.Input) (*connector.Output, error) {
		return &connector.Output{Read: 1}, nil
	}
	res := pass(t, f, time.Hour)
	if res.Status != connector.StatusUsed || hasGap(res, "pass-timeout", connector.CodeTimeout) {
		t.Fatalf("status %q gaps %+v", res.Status, res.Gaps)
	}
}
