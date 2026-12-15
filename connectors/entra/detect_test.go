package entra_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/entra"
	"github.com/trustabl/shadow-ai/connectors/entra/entratest"
	"github.com/trustabl/shadow-ai/connectors/internal/goldentest"
)

const azCommand = "az account get-access-token --resource-type ms-graph --output json"

// detectEnv is a machine with vars and az output, whose client, when withClient
// is set, sends every request to the stand-in. FakeEnv's own client would reach
// Microsoft, so it is always replaced.
func detectEnv(t *testing.T, fake *entratest.Fake, vars map[string]string, az string) connector.Env {
	t.Helper()
	fe := connectortest.FakeEnv{GOOS: "linux", Home: "/home/test", Vars: vars}
	if az != "" {
		fe.Output = map[string][]byte{azCommand: []byte(az)}
	}
	env := fe.Env()
	env.Client = nil
	if fake != nil {
		env.Client = goldentest.RoutedClient(t, fake.Handler())
	}
	return env
}

func azureVars() map[string]string {
	return map[string]string{
		"AZURE_TENANT_ID":     entratest.DemoTenant,
		"AZURE_CLIENT_ID":     entratest.DemoClientID,
		"AZURE_CLIENT_SECRET": secret,
	}
}

func TestDetect_AzureVariables(t *testing.T) {
	fake := entratest.Demo(secret, connectortest.Now)
	av, err := entra.New().Detect(context.Background(), detectEnv(t, fake, azureVars(), ""))
	if err != nil {
		t.Fatal(err)
	}
	if !av.Detected || !av.Validated || av.From != "AZURE_CLIENT_SECRET" {
		t.Fatalf("availability %+v", av)
	}
	if av.Settings["tenant_id"] != entratest.DemoTenant || av.Settings["client_id"] != entratest.DemoClientID || av.Credential["client_secret"] != secret || len(av.Credential) != 1 {
		t.Errorf("found %v and a credential of %d fields", av.Settings, len(av.Credential))
	}
	if f, why := connector.CheckSettings(entra.New().Info().Spec, av.Settings, av.Credential); why != "" {
		t.Errorf("what was found fails the spec: %s %s", f, why)
	}
}

func TestDetect_AzureCLI(t *testing.T) {
	fake := entratest.Demo(secret, connectortest.Now)
	tok := fake.IssueToken()
	az := `{"accessToken": "` + tok + `", "tenant": "D4000000-0000-4000-8000-000000000001", "tokenType": "Bearer"}`
	av, err := entra.New().Detect(context.Background(), detectEnv(t, fake, nil, az))
	if err != nil {
		t.Fatal(err)
	}
	if !av.Detected || !av.Validated || av.From != "az account get-access-token" {
		t.Fatalf("availability %+v", av)
	}
	if av.Settings["tenant_id"] != "d4000000-0000-4000-8000-000000000001" || av.Credential["access_token"] != tok || av.Settings["client_id"] != "" {
		t.Errorf("found %v", av.Settings)
	}
}

// Variables win over the CLI, and a family's over Azure's own.
func TestFindCredential_Families(t *testing.T) {
	fake := entratest.Demo(secret, connectortest.Now)
	tok := fake.IssueToken()
	vars := azureVars()
	vars["TRUSTABL_ENTRA_TENANT_ID"] = entratest.DemoTenant
	vars["TRUSTABL_ENTRA_ACCESS_TOKEN"] = tok
	env := detectEnv(t, fake, vars, "")

	av, err := entra.FindCredential(context.Background(), env, "TRUSTABL_ENTRA_")
	if err != nil || av.From != "TRUSTABL_ENTRA_ACCESS_TOKEN" || av.Credential["access_token"] != tok || !av.Validated {
		t.Fatalf("family: %+v, %v", av, err)
	}
	// With no family, only Azure's own are read.
	av, err = entra.FindCredential(context.Background(), env)
	if err != nil || av.From != "AZURE_CLIENT_SECRET" {
		t.Fatalf("no family: %+v, %v", av, err)
	}
	// A family's client secret form comes before its access token.
	vars["TRUSTABL_ENTRA_CLIENT_ID"] = entratest.DemoClientID
	vars["TRUSTABL_ENTRA_CLIENT_SECRET"] = secret
	av, err = entra.FindCredential(context.Background(), detectEnv(t, fake, vars, ""), "TRUSTABL_ENTRA_")
	if err != nil || av.From != "TRUSTABL_ENTRA_CLIENT_SECRET" || av.Settings["client_id"] != entratest.DemoClientID {
		t.Fatalf("family secret: %+v, %v", av, err)
	}
}

// A credential Microsoft refuses comes back found, with the problem.
func TestDetect_Refused(t *testing.T) {
	fake := entratest.Demo("another-client-secret-value", connectortest.Now)
	av, err := entra.New().Detect(context.Background(), detectEnv(t, fake, azureVars(), ""))
	if p := connector.ProblemOf(err); err == nil || p.Code != connector.CodeCredentialRefused {
		t.Fatalf("error %v", err)
	}
	if !av.Detected || av.Validated || av.Credential["client_secret"] != secret {
		t.Errorf("availability %+v", av)
	}

	// A token the stand-in never issued is refused by the organization read.
	az := `{"accessToken": "a-token-the-tenant-never-issued", "tenant": "` + entratest.DemoTenant + `"}`
	av, err = entra.New().Detect(context.Background(), detectEnv(t, entratest.Demo(secret, connectortest.Now), nil, az))
	if p := connector.ProblemOf(err); err == nil || p.Code != connector.CodeCredentialRefused || !av.Detected {
		t.Fatalf("token: %+v, %v", av, err)
	}
}

// A refusal for a permission still shows the credential works; an answer that is
// no verdict leaves it unvalidated.
func TestDetect_Verdicts(t *testing.T) {
	fake := entratest.Demo(secret, connectortest.Now)
	fake.Deny = map[string]bool{entratest.ReadOrganization: true}
	av, err := entra.New().Detect(context.Background(), detectEnv(t, fake, azureVars(), ""))
	if err != nil || !av.Validated {
		t.Fatalf("a permission refusal: %+v, %v", av, err)
	}

	env := detectEnv(t, nil, azureVars(), "")
	env.Client = goldentest.RoutedClient(t, failing{})
	av, err = entra.New().Detect(context.Background(), env)
	if err != nil || !av.Detected || av.Validated {
		t.Fatalf("a failing vendor: %+v, %v", av, err)
	}

	// With no client nothing is checked.
	av, err = entra.New().Detect(context.Background(), detectEnv(t, nil, azureVars(), ""))
	if err != nil || !av.Detected || av.Validated {
		t.Fatalf("no client: %+v, %v", av, err)
	}
}

// failing answers every request with a server error.
type failing struct{}

func (failing) ServeHTTP(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }

// A value that fails its check, or a credential without its tenant or client, is
// not returned. Neither is the CLI's answer when it is not what az prints.
func TestDetect_Incomplete(t *testing.T) {
	without := func(drop string) map[string]string {
		v := azureVars()
		delete(v, drop)
		return v
	}
	with := func(k, val string) map[string]string {
		v := azureVars()
		v[k] = val
		return v
	}
	for name, vars := range map[string]map[string]string{
		"no tenant":     without("AZURE_TENANT_ID"),
		"no client id":  without("AZURE_CLIENT_ID"),
		"no secret":     without("AZURE_CLIENT_SECRET"),
		"bad tenant":    with("AZURE_TENANT_ID", "Not A Tenant!"),
		"bad client id": with("AZURE_CLIENT_ID", "not-a-guid"),
		"short secret":  with("AZURE_CLIENT_SECRET", "short"),
		"blank secret":  with("AZURE_CLIENT_SECRET", "   "),
	} {
		t.Run(name, func(t *testing.T) {
			av, err := entra.New().Detect(context.Background(), detectEnv(t, nil, vars, ""))
			if err != nil || av.Detected || len(av.Credential) != 0 {
				t.Fatalf("found %+v, %v", av, err)
			}
		})
	}
	for name, az := range map[string]string{
		"not json":       "ERROR: please run az login",
		"no token":       `{"tenant": "corp.test"}`,
		"no tenant":      `{"accessToken": "test-graph-access-token-0001"}`,
		"bad tenant":     `{"accessToken": "test-graph-access-token-0001", "tenant": "Not A Tenant!"}`,
		"short token":    `{"accessToken": "short", "tenant": "corp.test"}`,
		"token with gap": `{"accessToken": "test graph access token 0001", "tenant": "corp.test"}`,
	} {
		t.Run("az "+name, func(t *testing.T) {
			av, err := entra.New().Detect(context.Background(), detectEnv(t, nil, nil, az))
			if err != nil || av.Detected {
				t.Fatalf("found %+v, %v", av, err)
			}
		})
	}
}

// Nothing found, or only the variables the detect package reads for itself,
// finds nothing, and no request is made.
func TestDetect_NothingFound(t *testing.T) {
	fake := entratest.Demo(secret, connectortest.Now)
	for name, vars := range map[string]map[string]string{
		"empty": nil,
		"own": {
			"TRUSTABL_ENTRA_TENANT_ID":     entratest.DemoTenant,
			"TRUSTABL_ENTRA_CLIENT_ID":     entratest.DemoClientID,
			"TRUSTABL_ENTRA_CLIENT_SECRET": secret,
			"TRUSTABL_ENTRA_ACCESS_TOKEN":  "test-graph-access-token-0001",
		},
	} {
		t.Run(name, func(t *testing.T) {
			av, err := entra.New().Detect(context.Background(), detectEnv(t, fake, vars, ""))
			if err != nil || av.Detected || av.Credential != nil || av.From != "" {
				t.Fatalf("found %+v, %v", av, err)
			}
		})
	}
	if reqs := fake.Requests(); len(reqs) != 0 {
		t.Errorf("requests %v", reqs)
	}
}
