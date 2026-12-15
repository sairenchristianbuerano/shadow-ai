package idkit

import (
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/signatures"
)

// Bundle is the signatures bundle a pass matches with: the run's, or the one
// built into the binary when the run gave none.
func Bundle(in connector.Input) (*signatures.Bundle, error) {
	if in.Signatures != nil {
		return in.Signatures, nil
	}
	b, err := signatures.Embedded()
	if err != nil {
		return nil, connector.Problemf(connector.CodeProviderError, "the built-in signatures bundle could not be read")
	}
	return b, nil
}

// UTCSecond writes t in UTC to the second, the form observations hold.
func UTCSecond(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format(time.RFC3339)
}
