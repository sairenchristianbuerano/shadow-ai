package risk

import (
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// testNow is the time a run started, used by every test.
var testNow = time.Date(2026, 11, 9, 3, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

// factorsOf maps each factor name to its points.
func factorsOf(fs []schema.Factor) map[string]int {
	m := make(map[string]int, len(fs))
	for _, f := range fs {
		m[f.Factor] = f.Points
	}
	return m
}

// sumOf adds up the points of all factors.
func sumOf(fs []schema.Factor) int {
	n := 0
	for _, f := range fs {
		n += f.Points
	}
	return n
}

// trustablHook is a managed hook that can block and runs Trustabl's own policy
// program.
var trustablHook = Hook{CanBlock: true, Program: ProgramTrustabl}

// otherHook is a managed hook that can block and runs a third party's program.
var otherHook = Hook{CanBlock: true, Program: ProgramThirdParty}
