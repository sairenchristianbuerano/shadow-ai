package idkit

import (
	"errors"
	"log/slog"

	"github.com/trustabl/shadow-ai/connector"
)

// Logger is log, or a logger that discards everything when log is nil.
func Logger(log *slog.Logger) *slog.Logger {
	if log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return log
}

// Gap adds a gap once, with a reason code, and logs what it means for a person.
// The sentence names no value read from the provider.
func Gap(out *connector.Output, log *slog.Logger, name, code, sentence string) {
	out.AddGap(name, code)
	Logger(log).Info(sentence, "gap", name, "reason", code)
}

// ReadCode is the reason code of a gap left by a read that failed with err:
// budget_spent when the pass's budget for the API ran out, else the code of the
// problem err is.
func ReadCode(err error) string {
	if errors.Is(err, connector.ErrBudgetSpent) {
		return connector.CodeBudgetSpent
	}
	if code := connector.ProblemOf(err).Code; connector.IsProblemCode(code) {
		return code
	}
	return connector.CodeProviderError
}
