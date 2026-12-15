package platform

import (
	"errors"
	"fmt"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
)

func TestGapReason(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("listing: %w", connector.ErrBudgetSpent), connector.CodeBudgetSpent},
		{&connector.APIError{Status: 403}, connector.CodeMissingPermission},
		{fmt.Errorf("reading: %w", &connector.APIError{Status: 401}), connector.CodeCredentialRefused},
		{connector.Problemf(connector.CodeUnreachable, "down"), connector.CodeUnreachable},
		{errors.New("something"), connector.CodeProviderError},
		{nil, connector.CodePartial},
	}
	for _, tc := range cases {
		if got := GapReason(tc.err); got != tc.want {
			t.Errorf("GapReason(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestPlainAllowed(t *testing.T) {
	if !PlainAllowed(connectortest.Client()) {
		t.Error("a test client sends plain http")
	}
	if PlainAllowed(connector.NewClient(connector.ClientOptions{})) {
		t.Error("a default client does not send plain http")
	}
	if PlainAllowed(nil) {
		t.Error("no client allows nothing")
	}
}
