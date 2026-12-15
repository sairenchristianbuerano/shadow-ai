// Package platform holds what the platform connectors share.
package platform

import (
	"errors"

	"github.com/trustabl/shadow-ai/connector"
)

// GapReason is the reason for a gap that err caused: budget_spent when the
// pass's request budget ran out, else the error's problem code, such as
// missing_permission or unreachable.
func GapReason(err error) string {
	if err == nil {
		return connector.CodePartial
	}
	if errors.Is(err, connector.ErrBudgetSpent) {
		return connector.CodeBudgetSpent
	}
	return connector.ProblemOf(err).Code
}

// PlainAllowed reports whether c sends plain http, which only a client made
// for tests does. A reader allows a loopback address or an http link only
// then.
func PlainAllowed(c *connector.Client) bool {
	if c == nil {
		return false
	}
	_, err := c.BaseURL("http://plain.invalid")
	return err == nil
}
