package report

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/trustabl/shadow-ai/schema"
)

// The exit codes of a run. 1 is never used.
const (
	// ExitOK means the report was written and at least one source was read in full.
	ExitOK = 0
	// ExitError means bad flags, a report that could not be written, or an
	// internal error.
	ExitError = 2
	// ExitUnreadable means endpoint mode could not read this machine.
	ExitUnreadable = 3
	// ExitFailOn means an agent met the --fail-on band.
	ExitFailOn = 4
	// ExitPartial means the report was written but no source was read in full.
	ExitPartial = 5
	// ExitPushFailed means sending the report to the Console failed.
	ExitPushFailed = 6
)

// Outcome says what happened in a run, for ExitCode.
type Outcome struct {
	// Err is a bad flag, a report that could not be written or an internal
	// error.
	Err bool
	// Unreadable is endpoint mode that could not read this machine.
	Unreadable bool
	// NoneInFull is a run in which no source was read in full.
	NoneInFull bool
	// FailOnMet is an agent at or above the --fail-on band.
	FailOnMet bool
	// PushFailed is a failed send to the Console.
	PushFailed bool
}

// ExitCode returns the exit code for o. When several apply, the first of 2,
// 3, 5, 4 and 6 wins. With none it returns 0.
func ExitCode(o Outcome) int {
	switch {
	case o.Err:
		return ExitError
	case o.Unreadable:
		return ExitUnreadable
	case o.NoneInFull:
		return ExitPartial
	case o.FailOnMet:
		return ExitFailOn
	case o.PushFailed:
		return ExitPushFailed
	}
	return ExitOK
}

// ReadInFull reports whether any source was read in full, which is a source
// with the status used.
func ReadInFull(sources []schema.SourceEntry) bool {
	for _, s := range sources {
		if s.Status == "used" {
			return true
		}
	}
	return false
}

func bandRank(band string) int {
	switch band {
	case "low":
		return 1
	case "medium":
		return 2
	case "high":
		return 3
	}
	return 0
}

// FailOn returns the agents whose band is at or above threshold, in id order.
// The threshold is high or medium. An agent with no band never meets it. A
// partial score counts by its floor's band, which is the band the agent
// holds. The input is not changed.
func FailOn(threshold string, agents []schema.Agent) ([]schema.Agent, error) {
	if threshold != "high" && threshold != "medium" {
		return nil, fmt.Errorf("report: unknown --fail-on band %q: use high or medium", threshold)
	}
	limit := bandRank(threshold)
	var met []schema.Agent
	for _, a := range agents {
		if bandRank(a.Band) >= limit {
			met = append(met, a)
		}
	}
	slices.SortStableFunc(met, func(a, b schema.Agent) int { return cmp.Compare(a.ID, b.ID) })
	return met, nil
}
