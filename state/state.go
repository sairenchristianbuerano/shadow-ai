package state

import "sync"

// State is the small state kept between runs. It is safe for use by several
// goroutines.
type State struct {
	mu      sync.Mutex
	agents  idTable
	devices idTable
}

// New returns an empty State held in memory.
func New() *State {
	return &State{agents: newIDTable(), devices: newIDTable()}
}
