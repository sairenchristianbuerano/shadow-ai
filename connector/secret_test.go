package connector

import (
	"strings"
	"testing"
)

func TestLooksLikeCredential(t *testing.T) {
	yes := []string{
		"gh" + "p_" + strings.Repeat("a", 36),
		"ci-AK" + "IA" + strings.Repeat("A", 16),
		"-----BEGIN PRIVATE KEY",
		"https://corp.test/x",
		"svc:hunter2@db",
		"aB3dE9fG2hJ5kL8mN1pQ7rS4tU6",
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
