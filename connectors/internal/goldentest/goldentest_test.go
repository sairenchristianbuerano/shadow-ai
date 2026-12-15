package goldentest

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/internal/idkit"
	"github.com/trustabl/shadow-ai/schema"
)

// acme is a tiny connector for the tests: it reads one list of grants.
type acme struct{}

func (acme) Info() connector.Info {
	return connector.Info{
		ID:       "acme",
		Name:     "Acme",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess},
		Category: connector.CategoryIdentity,
		Mode:     connector.ModeSnapshot,
		Spec: connector.Spec{
			Settings:    []connector.Field{{Name: "base_url"}},
			Credentials: []connector.CredentialForm{{Name: "token", Fields: []connector.Field{{Name: "token", Required: true}}}},
		},
	}
}

func (acme) Detect(context.Context, connector.Env) (connector.Availability, error) {
	return connector.Availability{}, nil
}

func (acme) Sync(ctx context.Context, in connector.Input) (*connector.Output, error) {
	var list []struct {
		Client string `json:"client"`
		Person string `json:"person"`
	}
	base := in.Endpoint("acme", "https://acme.test")
	if _, err := in.Client.GetJSON(ctx, connector.Request{URL: base + "/agents", Template: "/agents", API: "acme"}, &list); err != nil {
		return nil, err
	}
	sink := &idkit.Sink{Provider: "acme", ClientNamespace: "acme", Role: connector.RoleFound, Grants: true, People: true}
	out := &connector.Output{Read: 1 + len(list)}
	for _, g := range list {
		sink.Add(schema.Observation{
			Kind:        schema.KindAgent,
			Source:      "idp:acme.test",
			ObservedAt:  idkit.UTCSecond(in.Now),
			Layer:       4,
			AgentType:   "personal_agent",
			Name:        "Claude",
			Fingerprint: "oauth:" + g.Client + ":" + g.Person,
			Confidence:  85,
			Evidence: schema.Evidence{
				"kind": "oauth_grant", "provider": "acme", "client_id": g.Client,
				"granted_at": "2026-01-10T00:00:00Z", "scopes": []string{"mcp.read"},
			},
			Person: g.Person,
		}, idkit.Extra{App: "Claude", PersonEvidence: schema.Evidence{"kind": "api_record", "provider": "acme", "endpoint": "/agents"}})
	}
	out.Observations = sink.Observations()
	idkit.Gap(out, in.Log, "acme-audit-log", connector.CodeNotLicensed, "the audit log needs a plan this account lacks")
	return out, nil
}

func standIn() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agents" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"client":"0oa2claudeoidc","person":"dana@corp.test"}]`)
	})
}

func template() Set {
	return Set{
		Settings:       map[string]string{},
		CredentialForm: "token",
		Endpoints:      []string{"acme"},
	}
}

var credential = map[string]string{"token": "fake-token-1"}

func record(t *testing.T) (string, Set) {
	t.Helper()
	dir := t.TempDir()
	Record(t, filepath.Join(dir, "demo.json"), acme{}, standIn(), template(), credential)
	return dir, Load(t, os.DirFS(dir), "demo.json")
}

func TestRecordLoadRun(t *testing.T) {
	_, set := record(t)
	if set.Connector != "acme" || len(set.Recording.Exchanges) != 1 || len(set.Want.Observations) != 3 || len(set.Want.Gaps) != 1 {
		t.Fatalf("recorded set: connector %q, %d exchanges, %d observations, %d gaps",
			set.Connector, len(set.Recording.Exchanges), len(set.Want.Observations), len(set.Want.Gaps))
	}
	Run(t, acme{}, set, credential)
}

func TestRunComparisonsCatchDrift(t *testing.T) {
	_, set := record(t)
	recorded := set.Want.Observations
	set.Want.Unattributed = 2
	// The comparisons Run makes, checked directly so no subtest fails.
	srv := connectortest.NewServer(t, set.Recording)
	out := pass(t, acme{}, set, srv.URL, credential)
	if out.Unattributed == set.Want.Unattributed {
		t.Error("a changed Want.Unattributed should differ from the pass")
	}
	if canonical(t, out.Observations) != canonical(t, recorded) {
		t.Error("the same pass should make the same observations")
	}
	set.Want.Observations = recorded[:1]
	if canonical(t, out.Observations) == canonical(t, set.Want.Observations) {
		t.Error("a dropped observation should differ")
	}
}

func TestCanonical(t *testing.T) {
	if got := canonical(t, []string(nil)); got != "[]" {
		t.Errorf("nil list = %q", got)
	}
	if got := canonical(t, []string{}); got != "[]" {
		t.Errorf("empty list = %q", got)
	}
	a := canonical(t, map[string]any{"b": 1, "a": 2})
	b := canonical(t, map[string]any{"a": 2, "b": 1})
	if a != b {
		t.Errorf("map order matters: %s vs %s", a, b)
	}
}

func TestRoutedClient(t *testing.T) {
	var gotPath, gotQuery string
	c := RoutedClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	var v struct{ OK bool }
	if _, err := c.GetJSON(context.Background(), connector.Request{URL: "https://acme.test/x?y=1", Template: "/x", API: "acme"}, &v); err != nil {
		t.Fatal(err)
	}
	if !v.OK || gotPath != "/x" || gotQuery != "y=1" {
		t.Errorf("handler saw %q %q, ok %v", gotPath, gotQuery, v.OK)
	}
}
