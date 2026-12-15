package detect

import (
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
)

func TestVarName(t *testing.T) {
	if got := VarName("okta", "token"); got != "TRUSTABL_OKTA_TOKEN" {
		t.Errorf("got %q", got)
	}
	if got := VarName("agent-365", "client_id"); got != "TRUSTABL_AGENT_365_CLIENT_ID" {
		t.Errorf("got %q", got)
	}
}

func fakeWith(id string, settings []string, creds []string) connector.Connector {
	f := connectortest.NewFake(id)
	var sp connector.Spec
	for _, s := range settings {
		sp.Settings = append(sp.Settings, connector.Field{Name: s})
	}
	if len(creds) > 0 {
		form := connector.CredentialForm{Name: "token"}
		for _, c := range creds {
			form.Fields = append(form.Fields, connector.Field{Name: c})
		}
		sp.Credentials = []connector.CredentialForm{form}
	}
	f.Meta.Spec = sp
	return f
}

func TestCheckVarNames_Collision(t *testing.T) {
	reg := func(cs ...connector.Connector) *connector.Registry {
		r, err := connector.NewRegistry(cs...)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	err := CheckVarNames(reg(fakeWith("a-b", []string{"c"}, nil), fakeWith("a", []string{"b_c"}, nil)))
	if err == nil || !strings.Contains(err.Error(), "TRUSTABL_A_B_C") || !strings.Contains(err.Error(), "a-b") || !strings.Contains(err.Error(), "a") {
		t.Errorf("cross-connector collision: %v", err)
	}
	err = CheckVarNames(reg(fakeWith("okta", []string{"token"}, []string{"token"})))
	if err == nil || !strings.Contains(err.Error(), "TRUSTABL_OKTA_TOKEN") {
		t.Errorf("setting and credential collision: %v", err)
	}
	if err := CheckVarNames(reg(fakeWith("okta", []string{"domain"}, []string{"token"}), fakeWith("github", nil, []string{"token"}))); err != nil {
		t.Errorf("distinct names: %v", err)
	}
	if err := CheckVarNames(reg()); err != nil {
		t.Errorf("empty registry: %v", err)
	}
}
