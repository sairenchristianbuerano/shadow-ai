package detect

import (
	"errors"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
)

func oktaSpec() connector.Spec {
	return connector.Spec{
		Settings: []connector.Field{{Name: "domain", Required: true}, {Name: "client_id"}},
		Credentials: []connector.CredentialForm{
			{Name: "token", Fields: []connector.Field{{Name: "token", Required: true}}},
			{Name: "private_key", Fields: []connector.Field{{Name: "key_id", Required: true}, {Name: "private_key", Required: true}}},
		},
		FormSettings:    map[string][]string{"private_key": {"client_id"}},
		AddressSettings: []string{"domain"},
	}
}

func oktaInfo() connector.Info {
	return connector.Info{ID: "okta", Name: "Okta", Spec: oktaSpec()}
}

func vars(kv ...string) func(string) (string, bool) {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func hasNote(r resolved, sub string) bool {
	for _, n := range r.notes {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}

func TestResolve_Variables(t *testing.T) {
	p := planted()
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "acme.okta.com", "TRUSTABL_OKTA_TOKEN", p), nil, nil, connector.Availability{})
	if r.status != StatusReady || r.origin != OriginEnv || r.form != "token" || r.from != "TRUSTABL_OKTA_TOKEN" {
		t.Fatalf("got %+v", r.status)
	}
	if r.credential["token"] != p || r.settings["domain"] != "acme.okta.com" {
		t.Error("values not carried")
	}
}

func TestResolve_VariablesFromNamesFollowFormOrder(t *testing.T) {
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "acme.okta.com", "TRUSTABL_OKTA_PRIVATE_KEY", "k", "TRUSTABL_OKTA_KEY_ID", "i", "TRUSTABL_OKTA_CLIENT_ID", "c"), nil, nil, connector.Availability{})
	if r.status != StatusReady || r.form != "private_key" || r.from != "TRUSTABL_OKTA_KEY_ID, TRUSTABL_OKTA_PRIVATE_KEY" {
		t.Fatalf("status %q form %q from %q why %q", r.status, r.form, r.from, r.why)
	}
}

func TestResolve_KeychainBeforeFound(t *testing.T) {
	item := &Item{Form: "token", Settings: map[string]string{"domain": "acme.okta.com"}, Credential: Secret{"token": "stored"}}
	found := connector.Availability{Detected: true, Credential: map[string]string{"token": "found"}, From: "okta-cli", Settings: map[string]string{"domain": "acme.okta.com"}}
	r := resolve(oktaInfo(), vars(), item, nil, found)
	if r.status != StatusReady || r.origin != OriginKeychain || r.from != "OS keychain" || r.credential["token"] != "stored" {
		t.Fatalf("got status %q origin %q", r.status, r.origin)
	}
}

func TestResolve_FoundLast(t *testing.T) {
	found := connector.Availability{Detected: true, Credential: map[string]string{"token": "x"}, From: "okta-cli", Settings: map[string]string{"domain": "acme.okta.com"}}
	r := resolve(oktaInfo(), vars(), nil, ErrNotStored, found)
	if r.status != StatusReady || r.origin != OriginFound || r.from != "okta-cli" {
		t.Fatalf("got status %q origin %q why %q", r.status, r.origin, r.why)
	}
}

func TestResolve_VariablesOverrideSettings(t *testing.T) {
	item := &Item{Form: "token", Settings: map[string]string{"domain": "acme.okta.com"}, Credential: Secret{"token": "stored"}}
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "other.okta.com"), item, nil, connector.Availability{Detected: true})
	if r.status != StatusMissing || r.credential != nil {
		t.Fatalf("status %q", r.status)
	}
	if !hasNote(r, `the stored credential was given for another domain; run "trustabl-discover connect okta" again`) {
		t.Errorf("notes %v", r.notes)
	}
}

func TestResolve_AddressEmptyDiffers(t *testing.T) {
	item := &Item{Form: "token", Settings: map[string]string{"domain": ""}, Credential: Secret{"token": "stored"}}
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "acme.okta.com"), item, nil, connector.Availability{Detected: true})
	if r.status != StatusMissing {
		t.Fatalf("status %q", r.status)
	}
}

func TestResolve_FoundForAnotherAddress(t *testing.T) {
	item := &Item{Form: "token", Settings: map[string]string{"domain": "acme.okta.com"}, Credential: Secret{}}
	found := connector.Availability{Detected: true, Credential: map[string]string{"token": "x"}, From: "okta-cli", Settings: map[string]string{"domain": "other.okta.com"}}
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "acme.okta.com"), item, nil, found)
	if r.status != StatusMissing || r.credential != nil {
		t.Fatalf("status %q", r.status)
	}
}

func TestResolve_IncompleteVariablesDoNotFallThrough(t *testing.T) {
	item := &Item{Form: "token", Settings: map[string]string{"domain": "acme.okta.com"}, Credential: Secret{"token": "stored"}}
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "acme.okta.com", "TRUSTABL_OKTA_KEY_ID", "i"), item, nil, connector.Availability{Detected: true})
	if r.status != StatusIncomplete || !strings.Contains(r.why, "credential.private_key") || r.origin != OriginEnv {
		t.Fatalf("status %q why %q origin %q", r.status, r.why, r.origin)
	}
	if r.credential["token"] != "" {
		t.Error("the item was used")
	}
}

func TestResolve_MissingSetting(t *testing.T) {
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_TOKEN", planted()), nil, nil, connector.Availability{})
	if r.status != StatusIncomplete || !strings.Contains(r.why, "settings.domain") || strings.Contains(r.why, planted()) {
		t.Fatalf("status %q why %q", r.status, r.why)
	}
}

func TestResolve_DamagedItem(t *testing.T) {
	found := connector.Availability{Detected: true, Credential: map[string]string{"token": "x"}, From: "okta-cli", Settings: map[string]string{"domain": "acme.okta.com"}}
	r := resolve(oktaInfo(), vars(), nil, ErrItemDamaged, found)
	if !hasNote(r, `the stored credential cannot be read; run "trustabl-discover connect okta" again`) {
		t.Errorf("notes %v", r.notes)
	}
	if r.status != StatusReady || r.origin != OriginFound {
		t.Errorf("status %q origin %q", r.status, r.origin)
	}
}

func TestResolve_KeychainDidNotAnswer(t *testing.T) {
	r := resolve(oktaInfo(), vars(), nil, errors.New("boom"), connector.Availability{Detected: true})
	if !hasNote(r, "the OS keychain did not answer") || r.status != StatusMissing {
		t.Errorf("status %q notes %v", r.status, r.notes)
	}
}

func TestResolve_NoCredentialForm(t *testing.T) {
	info := connector.Info{ID: "plain", Name: "Plain"}
	r := resolve(info, vars(), nil, nil, connector.Availability{Detected: true})
	if r.status != StatusReady || r.origin != "" {
		t.Fatalf("status %q origin %q", r.status, r.origin)
	}
	r = resolve(info, vars(), nil, nil, connector.Availability{})
	if r.status != StatusNotDetected {
		t.Fatalf("status %q", r.status)
	}
}

func TestResolve_FoundCredentialOfNoForm(t *testing.T) {
	p := planted()
	found := connector.Availability{Detected: true, Credential: map[string]string{"password": p}, From: "okta-cli", Settings: map[string]string{"domain": "acme.okta.com"}}
	r := resolve(oktaInfo(), vars(), nil, nil, found)
	if r.status != StatusIncomplete || !strings.Contains(r.why, "credential") || strings.Contains(r.why, p) {
		t.Fatalf("status %q why %q", r.status, r.why)
	}
}

func TestResolve_SettingsNotInSpecDropped(t *testing.T) {
	found := connector.Availability{Detected: true, Credential: map[string]string{"token": "x"}, From: "okta-cli", Settings: map[string]string{"domain": "acme.okta.com", "region": "eu"}}
	r := resolve(oktaInfo(), vars(), nil, nil, found)
	if r.status != StatusReady {
		t.Fatalf("status %q why %q", r.status, r.why)
	}
	if _, ok := r.settings["region"]; ok {
		t.Error("region kept")
	}
}

func TestResolve_NotDetectedNoCredential(t *testing.T) {
	r := resolve(oktaInfo(), vars(), nil, ErrNotStored, connector.Availability{})
	if r.status != StatusNotDetected {
		t.Fatalf("status %q", r.status)
	}
}

func TestResolve_VariablesReadyWithoutDetection(t *testing.T) {
	r := resolve(oktaInfo(), vars("TRUSTABL_OKTA_DOMAIN", "acme.okta.com", "TRUSTABL_OKTA_TOKEN", "x"), nil, nil, connector.Availability{})
	if r.status != StatusReady {
		t.Fatalf("status %q", r.status)
	}
}
