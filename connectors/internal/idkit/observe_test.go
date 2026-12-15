package idkit

import (
	"reflect"
	"slices"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/schema"
)

func testInfo() connector.Info {
	return connector.Info{
		ID:       "okta",
		Name:     "Okta",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess},
		Category: connector.CategoryIdentity,
		Mode:     connector.ModeIncremental,
	}
}

func grantAgent(client, person string) schema.Observation {
	return schema.Observation{
		Kind:        schema.KindAgent,
		Source:      "idp:acme.okta.com",
		ObservedAt:  "2026-01-14T09:30:00Z",
		Layer:       4,
		AgentType:   "personal_agent",
		Name:        "Claude",
		Fingerprint: "oauth:" + client + ":" + person,
		Confidence:  85,
		Evidence: schema.Evidence{
			"kind":       "oauth_grant",
			"provider":   "okta",
			"client_id":  client,
			"granted_at": "2026-01-14T09:30:00Z",
			"scopes":     []string{"mcp.read", "tickets.read"},
		},
		Person: person,
	}
}

func TestSinkConsent(t *testing.T) {
	s := &Sink{Provider: "okta", ClientNamespace: "okta", Role: connector.RoleFound, Grants: true, People: true}
	consent := schema.Evidence{"kind": "log_event", "provider": "okta", "event": "app.oauth2.as.consent.grant"}
	s.Add(grantAgent("0oa2claudeoidc", "dana@corp.test"), Extra{App: "Claude", PersonEvidence: consent})
	got := s.Observations()
	if len(got) != 3 {
		t.Fatalf("got %d observations, want 3", len(got))
	}
	agent, grant, principal := got[0], got[1], got[2]
	wantKeys := []string{"oauth-client:okta:0oa2claudeoidc", "oauth:0oa2claudeoidc:dana@corp.test"}
	if agent.Kind != schema.KindAgent || agent.Role != "found" || !slices.Equal(agent.Keys, wantKeys) {
		t.Errorf("agent = %s %s %v", agent.Kind, agent.Role, agent.Keys)
	}
	if grant.Kind != schema.KindGrant || grant.Role != "access" || grant.Source != agent.Source ||
		grant.ObservedAt != agent.ObservedAt || grant.Confidence != agent.Confidence || !slices.Equal(grant.Keys, wantKeys) {
		t.Errorf("grant = %+v", grant)
	}
	wantAttrs := schema.Attributes{
		"provider": "okta", "client_id": "0oa2claudeoidc", "scopes": []string{"mcp.read", "tickets.read"},
		"person": "dana@corp.test", "granted_at": "2026-01-14T09:30:00Z", "app": "Claude",
	}
	if !reflect.DeepEqual(grant.Attributes, wantAttrs) {
		t.Errorf("grant attributes = %v", grant.Attributes)
	}
	wantPrincipal := schema.Attributes{"address": "dana@corp.test", "principal_type": "person", "provider": "okta"}
	if principal.Kind != schema.KindPrincipal || principal.Role != "identity" || principal.Confidence != PrincipalConfidence ||
		!slices.Equal(principal.Keys, []string{"email:dana@corp.test"}) || !reflect.DeepEqual(principal.Attributes, wantPrincipal) ||
		!reflect.DeepEqual(principal.Evidence, consent) {
		t.Errorf("principal = %+v", principal)
	}

	// A sign-in of the same person adds the agent only.
	s.Add(schema.Observation{
		Kind: schema.KindAgent, Source: "idp:acme.okta.com", ObservedAt: "2026-01-14T09:31:00Z", Layer: 4,
		AgentType: "personal_agent", Name: "Claude", Fingerprint: "oauth:0oa2claudeoidc:dana@corp.test", Confidence: 70,
		Evidence: schema.Evidence{"kind": "log_event", "provider": "okta", "event": "user.authentication.sso"},
		Person:   "dana@corp.test",
	}, Extra{})
	got = s.Observations()
	if len(got) != 4 || got[3].Kind != schema.KindAgent || !slices.Equal(got[3].Keys, wantKeys) {
		t.Fatalf("after a sign-in: %d observations, last %+v", len(got), got[len(got)-1])
	}

	out := &connector.Output{Read: 1, Observations: got}
	if problems := connectortest.CheckOutput(testInfo(), out); len(problems) > 0 {
		t.Errorf("output check: %v", problems)
	}
}

func TestSinkAccessOnly(t *testing.T) {
	s := &Sink{Provider: "slack", ClientNamespace: "slack", Role: connector.RoleAccess, Grants: true}
	install := grantAgent("A0DEMOCHATGPT", "dana@corp.test")
	install.Evidence["provider"] = "slack"
	s.Add(install, Extra{})
	got := s.Observations()
	if len(got) != 2 || got[0].Role != "access" || got[1].Kind != schema.KindGrant {
		t.Fatalf("install gave %d observations: %+v", len(got), got)
	}
	s = &Sink{Provider: "slack", ClientNamespace: "slack", Role: connector.RoleAccess, Grants: true}
	s.Add(schema.Observation{
		Kind: schema.KindAgent, Source: "workspace:acme", ObservedAt: "2026-01-14T09:30:00Z", Layer: 3,
		AgentType: "personal_agent", Name: "ChatGPT", Fingerprint: "platform:slack:A0DEMOCHATGPT", Confidence: 95,
		Evidence: schema.Evidence{"platform": "slack", "agent_id": "A0DEMOCHATGPT"},
	}, Extra{})
	got = s.Observations()
	if len(got) != 1 {
		t.Fatalf("platform record gave %d observations", len(got))
	}
	if !slices.Equal(got[0].Keys, []string{"oauth-client:slack:A0DEMOCHATGPT", "platform:slack:A0DEMOCHATGPT"}) {
		t.Errorf("keys = %v", got[0].Keys)
	}
}

func TestSinkEntraApp(t *testing.T) {
	const app = "4f1d2c3b-5a6e-4d7c-9b8a-1e2f3a4b5c6d"
	const obj = "8a7b6c5d-4e3f-4a2b-8c1d-0e9f8a7b6c5d"
	s := &Sink{Provider: "entra", ClientNamespace: "entra", Role: connector.RoleFound, Grants: true, People: true}
	a := grantAgent(app, "")
	a.Fingerprint = "platform:entra:" + app
	s.Add(a, Extra{AdminConsent: true})
	got := s.Observations()
	if len(got) != 2 {
		t.Fatalf("got %d observations", len(got))
	}
	wantKeys := []string{"entra-app:" + app, "oauth-client:entra:" + app, "platform:entra:" + app}
	if !slices.Equal(got[0].Keys, wantKeys) {
		t.Errorf("agent keys = %v", got[0].Keys)
	}
	if got[1].Kind != schema.KindGrant || got[1].Attributes["admin_consent"] != true {
		t.Errorf("grant = %+v", got[1])
	}
	if _, has := got[1].Attributes["person"]; has {
		t.Error("an app-level grant should name no person")
	}

	// Person keys land on the principal and merge on a second Add.
	s = &Sink{Provider: "entra", ClientNamespace: "entra", Role: connector.RoleFound, Grants: true, People: true}
	record := schema.Evidence{"kind": "api_record", "provider": "entra", "endpoint": "/oauth2PermissionGrants"}
	s.Add(grantAgent(app, "dana@corp.test"), Extra{PersonKeys: []string{"entra-object:" + obj}, PersonEvidence: record})
	s.Add(grantAgent("00000003-0000-0000-c000-000000000001", "dana@corp.test"), Extra{PersonKeys: []string{"entra-object:" + obj}, PersonEvidence: record})
	var principals []schema.Observation
	for _, o := range s.Observations() {
		if o.Kind == schema.KindPrincipal {
			principals = append(principals, o)
		}
	}
	if len(principals) != 1 || !slices.Equal(principals[0].Keys, []string{"email:dana@corp.test", "entra-object:" + obj}) {
		t.Errorf("principals = %+v", principals)
	}
}

func TestKeySetDropsRefusedKeys(t *testing.T) {
	got := keySet(nil, "oauth-client:okta:", "", "nonsense", "email:dana@corp.test", "email:dana@corp.test")
	if !slices.Equal(got, []string{"email:dana@corp.test"}) {
		t.Errorf("keySet = %v", got)
	}
	if got := clientOf("oauth:abc:dana@corp.test"); got != "abc" {
		t.Errorf("clientOf oauth = %q", got)
	}
	if got := clientOf("platform:slack:A0X"); got != "A0X" {
		t.Errorf("clientOf platform = %q", got)
	}
	if got := clientOf("device:x"); got != "" {
		t.Errorf("clientOf other = %q", got)
	}
}

func TestSinkPrincipalEvidence(t *testing.T) {
	s := &Sink{Provider: "okta", ClientNamespace: "okta", Role: "found", Grants: true, People: true}
	// A grant with no record of the person adds no principal.
	s.Add(grantAgent("0oa2claudeoidc", "sam@corp.test"), Extra{})
	for _, o := range s.Observations() {
		if o.Kind == schema.KindPrincipal {
			t.Fatalf("a grant alone made a principal: %+v", o)
		}
	}
	signIn := func(at string) schema.Observation {
		return schema.Observation{
			Kind: schema.KindAgent, Source: "idp:acme.okta.com", ObservedAt: at, Layer: 4, AgentType: "personal_agent",
			Name: "ChatGPT", Fingerprint: "oauth:0oa1chatgptsaml:lee@corp.test", Confidence: 85, Person: "lee@corp.test",
			Evidence: schema.Evidence{"kind": "log_event", "provider": "okta", "event": "user.authentication.sso", "app": "x"},
		}
	}
	// A sign-in lends its event, without its other fields; a later sighting
	// moves the principal's time, an earlier one does not.
	s.Add(signIn("2026-01-14T09:30:00Z"), Extra{})
	s.Add(signIn("2026-01-15T09:30:00Z"), Extra{})
	s.Add(signIn("2026-01-13T09:30:00Z"), Extra{})
	var principals []schema.Observation
	for _, o := range s.Observations() {
		if o.Kind == schema.KindPrincipal {
			principals = append(principals, o)
		}
	}
	want := schema.Evidence{"kind": "log_event", "provider": "okta", "event": "user.authentication.sso"}
	if len(principals) != 1 || principals[0].ObservedAt != "2026-01-15T09:30:00Z" || !reflect.DeepEqual(principals[0].Evidence, want) {
		t.Errorf("principals = %+v", principals)
	}
}
