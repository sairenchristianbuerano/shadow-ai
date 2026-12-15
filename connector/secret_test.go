package connector

import (
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestLooksLikeCredential(t *testing.T) {
	yes := []string{
		"gh" + "p_" + strings.Repeat("a", 36),
		"ci-AK" + "IA" + strings.Repeat("A", 16),
		"-----BEGIN PRIVATE KEY",
		"https://corp.test/x",
		"svc:hunter2@db",
		strings.Repeat("aB3d", 7),
		"ey" + "J" + strings.Repeat("a", 20),
	}
	for _, s := range yes {
		if !looksLikeCredential(s) {
			t.Errorf("a credential went unseen (%d chars)", len(s))
		}
	}
	no := []string{
		"E0000047", "invalid_token", "rateLimitExceeded", "InvalidAuthenticationToken",
		"PERMISSION_DENIED", "AADSTS700016", "", "sk-learn", "resource_not_found",
	}
	for _, s := range no {
		if looksLikeCredential(s) {
			t.Errorf("%q was taken for a credential", s)
		}
	}
}

// TestLooksLikeCredential_MatchesTheSchema keeps the copy of the credential
// check in step with the report schema's, through a free-text list field whose
// shape takes every sample, so only the credential check decides.
func TestLooksLikeCredential_MatchesTheSchema(t *testing.T) {
	samples := map[string]bool{
		"gh" + "p_" + strings.Repeat("a1B2", 9):              true,
		"AK" + "IA" + "ABCDEFGHIJKLMNOP":                     true,
		"123456789" + ":" + "AA" + strings.Repeat("h1Bq", 8): true,
		strings.Repeat("q9Zx", 6):                            true,
		"Send an email":                                      false,
		"rateLimitExceeded":                                  false,
		"InvalidAuthenticationToken":                         false,
		"E0000047":                                           false,
	}
	for s, secret := range samples {
		kept, _ := schema.KeepEvidenceValues("platform_record", "tools", []string{s})
		if schemaTakes := len(kept) == 1; schemaTakes == secret {
			t.Errorf("schema takes a sample: %v, but it is a credential: %v", schemaTakes, secret)
		}
		if got := looksLikeCredential(s); got != secret {
			t.Errorf("looksLikeCredential = %v, want %v", got, secret)
		}
	}
}
