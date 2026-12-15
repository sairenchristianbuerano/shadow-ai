package report

import (
	"slices"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestExitCode(t *testing.T) {
	for mask := 0; mask < 32; mask++ {
		o := Outcome{
			Err:        mask&1 != 0,
			Unreadable: mask&2 != 0,
			NoneInFull: mask&4 != 0,
			FailOnMet:  mask&8 != 0,
			PushFailed: mask&16 != 0,
		}
		want := ExitOK
		switch {
		case o.Err:
			want = ExitError
		case o.Unreadable:
			want = ExitUnreadable
		case o.NoneInFull:
			want = ExitPartial
		case o.FailOnMet:
			want = ExitFailOn
		case o.PushFailed:
			want = ExitPushFailed
		}
		got := ExitCode(o)
		if got != want {
			t.Errorf("ExitCode(%+v) = %d, want %d", o, got, want)
		}
		if got == 1 {
			t.Errorf("ExitCode(%+v) = 1, which is never used", o)
		}
	}
}

func TestExitCode_Values(t *testing.T) {
	if ExitOK != 0 || ExitError != 2 || ExitUnreadable != 3 || ExitFailOn != 4 || ExitPartial != 5 || ExitPushFailed != 6 {
		t.Errorf("exit constants changed")
	}
}

func TestReadInFull(t *testing.T) {
	tests := []struct {
		name    string
		sources []schema.SourceEntry
		want    bool
	}{
		{"nil", nil, false},
		{"partial and failed", []schema.SourceEntry{{Status: "partial"}, {Status: "failed"}}, false},
		{"not connected and skipped", []schema.SourceEntry{{Status: "not_connected"}, {Status: "skipped"}}, false},
		{"one used", []schema.SourceEntry{{Status: "failed"}, {Status: "used"}}, true},
	}
	for _, tt := range tests {
		if got := ReadInFull(tt.sources); got != tt.want {
			t.Errorf("%s: ReadInFull = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestFailOn(t *testing.T) {
	agents := []schema.Agent{
		{ID: "dsc_00000000000000d4"},
		{ID: "dsc_00000000000000c3", Band: "low"},
		{ID: "dsc_00000000000000b2", Band: "medium", ScorePartial: true},
		{ID: "dsc_00000000000000a1", Band: "high"},
	}
	tests := []struct {
		threshold string
		want      []string
	}{
		{"high", []string{"dsc_00000000000000a1"}},
		{"medium", []string{"dsc_00000000000000a1", "dsc_00000000000000b2"}},
	}
	for _, tt := range tests {
		got, err := FailOn(tt.threshold, agents)
		if err != nil {
			t.Fatalf("FailOn(%q): %v", tt.threshold, err)
		}
		var ids []string
		for _, a := range got {
			ids = append(ids, a.ID)
		}
		if !slices.Equal(ids, tt.want) {
			t.Errorf("FailOn(%q) = %v, want %v", tt.threshold, ids, tt.want)
		}
	}
	if agents[0].ID != "dsc_00000000000000d4" || agents[3].ID != "dsc_00000000000000a1" {
		t.Errorf("FailOn changed the order of its input")
	}
}

func TestFailOn_BadThreshold(t *testing.T) {
	for _, bad := range []string{"", "low", "HIGH", "critical"} {
		got, err := FailOn(bad, []schema.Agent{{ID: "dsc_00000000000000a1", Band: "high"}})
		if err == nil || !strings.Contains(err.Error(), "use high or medium") {
			t.Errorf("FailOn(%q) error = %v, want one saying use high or medium", bad, err)
		}
		if got != nil {
			t.Errorf("FailOn(%q) returned agents with an error", bad)
		}
	}
}

func TestFailOn_NoneMeet(t *testing.T) {
	got, err := FailOn("high", []schema.Agent{{ID: "dsc_00000000000000c3", Band: "low"}})
	if err != nil || len(got) != 0 {
		t.Errorf("FailOn = %v, %v, want none and no error", got, err)
	}
}
