package connectortest_test

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/schema"
)

// acme reads the agents of a made-up builder platform.
type acme struct{}

func (acme) Info() connector.Info {
	return connector.Info{
		ID:       "acme",
		Name:     "Acme",
		Roles:    []connector.Role{connector.RoleFound},
		Category: connector.CategoryBuilder,
		Mode:     connector.ModeSnapshot,
		Spec: connector.Spec{
			Settings:        []connector.Field{{Name: "base_url", Required: true}},
			Credentials:     []connector.CredentialForm{{Name: "token", Fields: []connector.Field{{Name: "token", Required: true}}}},
			AddressSettings: []string{"base_url"},
		},
	}
}

func (acme) Detect(context.Context, connector.Env) (connector.Availability, error) {
	return connector.Availability{}, nil
}

type agent struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner string `json:"owner"`
}

func (acme) Sync(ctx context.Context, in connector.Input) (*connector.Output, error) {
	base, err := in.Client.BaseURL(in.Settings["base_url"])
	if err != nil {
		return nil, err
	}
	out := &connector.Output{}
	next := base.String() + "/api/v1/agents"
	for next != "" {
		var page []agent
		resp, err := in.Client.GetJSON(ctx, connector.Request{
			URL:      next,
			Template: "/api/v1/agents",
			Header:   http.Header{"Authorization": {"Bearer " + in.Credential["token"]}},
		}, &page)
		if err != nil {
			return nil, err
		}
		for _, a := range page {
			out.Read++
			out.Observations = append(out.Observations, schema.Observation{
				Kind:        schema.KindAgent,
				Source:      "platform:acme",
				ObservedAt:  in.Now.Format("2006-01-02T15:04:05Z"),
				Layer:       3,
				AgentType:   "builder_agent",
				Name:        a.Name,
				Fingerprint: "platform:acme:" + a.ID,
				Confidence:  90,
				Evidence:    schema.Evidence{"kind": "platform_record", "platform": "acme", "agent_id": a.ID},
				Role:        string(connector.RoleFound),
			})
		}
		next = connector.NextLink(resp.Header)
		if next != "" && !connector.SameOrigin(base.String(), next) {
			next = ""
		}
	}
	return out, nil
}

func TestExample_AcmeConnector(t *testing.T) {
	rec, err := connectortest.LoadRecording(os.DirFS("testdata"), "acme-agents.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := connectortest.NewServer(t, rec)

	runner := connector.Runner{
		Client: connectortest.Options(),
		Now:    func() time.Time { return connectortest.Now },
	}
	results, err := runner.Run(context.Background(), []connector.Job{{
		Connector:  acme{},
		Settings:   map[string]string{"base_url": srv.URL},
		Credential: map[string]string{"token": rec.Token},
	}})
	if err != nil || len(results) != 1 {
		t.Fatalf("run = %d results, %v", len(results), err)
	}
	res := results[0]
	if res.Status != connector.StatusUsed {
		t.Fatalf("status = %s, problem = %v", res.Status, res.Problem)
	}
	if res.Output == nil || len(res.Output.Observations) != 4 {
		t.Fatalf("output = %+v", res.Output)
	}
	connectortest.Check(t, acme{}.Info(), res.Output)

	eps := res.Interactions.Endpoints()
	if len(eps) != 1 || eps[0].Method != "GET" || eps[0].Template != "/api/v1/agents" || eps[0].Requests != 2 {
		t.Fatalf("endpoints = %+v", eps)
	}
}
