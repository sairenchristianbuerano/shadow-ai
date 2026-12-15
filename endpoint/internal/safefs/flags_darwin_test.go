//go:build darwin

package safefs

import (
	"syscall"
	"testing"
)

func TestDataless(t *testing.T) {
	if !dataless(&syscall.Stat_t{Flags: sfDataless}) {
		t.Error("the dataless flag was not seen")
	}
	if dataless(&syscall.Stat_t{Flags: 0}) {
		t.Error("a plain file read as dataless")
	}
}
