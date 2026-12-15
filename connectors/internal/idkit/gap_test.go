package idkit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
)

type recordHandler struct {
	mu    sync.Mutex
	lines []string
}

func (h *recordHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordHandler) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *recordHandler) WithGroup(string) slog.Handler            { return h }
func (h *recordHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%s", a.Key, a.Value)
		return true
	})
	h.mu.Lock()
	h.lines = append(h.lines, b.String())
	h.mu.Unlock()
	return nil
}

func TestReadCode(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&connector.APIError{Status: 403}, connector.CodeMissingPermission},
		{&connector.APIError{Status: 401}, connector.CodeCredentialRefused},
		{&connector.APIError{Status: 429}, connector.CodeRateLimited},
		{&connector.APIError{Status: 500}, connector.CodeProviderError},
		{fmt.Errorf("api %q: %w", "okta", connector.ErrBudgetSpent), connector.CodeBudgetSpent},
		{errors.New("x"), connector.CodeProviderError},
	}
	for _, c := range cases {
		if got := ReadCode(c.err); got != c.want {
			t.Errorf("ReadCode(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}

func TestGapLogsOnce(t *testing.T) {
	h := &recordHandler{}
	log := slog.New(h)
	out := &connector.Output{}
	Gap(out, log, "okta-system-log", connector.CodeMissingPermission, "the System Log could not be read")
	Gap(out, log, "okta-system-log", connector.CodeLimitReached, "again")
	gaps := out.SortedGaps()
	if len(gaps) != 1 || gaps[0].Reason != connector.CodeMissingPermission {
		t.Fatalf("gaps = %v", gaps)
	}
	joined := strings.Join(h.lines, "\n")
	if !strings.Contains(joined, "okta-system-log") || !strings.Contains(joined, "missing_permission") {
		t.Errorf("log = %q", joined)
	}
	// A nil logger must not panic.
	Gap(&connector.Output{}, nil, "x-gap", connector.CodePartial, "s")
}
