package idkit

import (
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/signatures"
)

func TestBundle(t *testing.T) {
	b, err := Bundle(connector.Input{})
	if err != nil || b == nil {
		t.Fatalf("embedded bundle: %v %v", b, err)
	}
	own := &signatures.Bundle{}
	got, err := Bundle(connector.Input{Signatures: own})
	if err != nil || got != own {
		t.Errorf("the run's bundle should win: %v %v", got, err)
	}
}

func TestUTCSecond(t *testing.T) {
	zone := time.FixedZone("x", 2*3600)
	at := time.Date(2026, 1, 14, 11, 30, 0, 999, zone)
	if got := UTCSecond(at); got != "2026-01-14T09:30:00Z" {
		t.Errorf("UTCSecond = %q", got)
	}
}
