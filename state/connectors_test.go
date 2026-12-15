package state

import (
	"strings"
	"testing"
	"time"
)

func TestConnectors_AnnounceOnce(t *testing.T) {
	s := New()
	if s.Announced("okta") {
		t.Fatal("announced before it was marked")
	}
	requireNoError(t, s.MarkAnnounced("okta"))
	requireNoError(t, s.MarkAnnounced("okta"))
	if !s.Announced("okta") {
		t.Error("not announced after it was marked")
	}
	if s.Announced("github") {
		t.Error("another connector reads as announced")
	}
	if s.Skipped("okta") {
		t.Error("announcing marks it skipped")
	}
}

func TestConnectors_Skip(t *testing.T) {
	s := New()
	if s.Skipped("slack") {
		t.Fatal("skipped before it was marked")
	}
	requireNoError(t, s.MarkSkipped("slack"))
	if !s.Skipped("slack") {
		t.Error("not skipped after it was marked")
	}
	if s.Announced("slack") {
		t.Error("skipping marks it announced")
	}
}

func TestConnectors_LastOK(t *testing.T) {
	s := New()
	if _, ok := s.LastOK("okta"); ok {
		t.Fatal("a time before any was set")
	}
	requireNoError(t, s.SetLastOK("okta", day(1)))
	at, ok := s.LastOK("okta")
	if !ok {
		t.Fatal("no time after it was set")
	}
	assertTime(t, day(1), at, "last ok")

	if err := s.SetLastOK("okta", time.Time{}); err == nil {
		t.Error("a zero time was accepted")
	}
	at, _ = s.LastOK("okta")
	assertTime(t, day(1), at, "last ok after a refused time")

	requireNoError(t, s.SetLastOK("github", day(2).Add(900*time.Millisecond)))
	at, _ = s.LastOK("github")
	assertTime(t, day(2), at, "sub-second time")
	if at.Location() != time.UTC {
		t.Error("the time is not UTC")
	}
}

func TestConnectors_RefuseBadIDs(t *testing.T) {
	s := New()
	for _, id := range []string{"", "Okta", "o k", "-okta", strings.Repeat("a", 65)} {
		if err := s.MarkAnnounced(id); err == nil {
			t.Errorf("MarkAnnounced accepted %q", id)
		}
		if err := s.MarkSkipped(id); err == nil {
			t.Errorf("MarkSkipped accepted %q", id)
		}
		if err := s.SetLastOK(id, day(1)); err == nil {
			t.Errorf("SetLastOK accepted %q", id)
		}
		if s.Announced(id) || s.Skipped(id) {
			t.Errorf("a flag reads true for %q", id)
		}
		if _, ok := s.LastOK(id); ok {
			t.Errorf("a time reads for %q", id)
		}
	}
	requireNoError(t, s.MarkAnnounced(strings.Repeat("a", 64)))
}

func TestLastOK_FailedSourceKeepsItsTime(t *testing.T) {
	dir := t.TempDir()

	s, err := Open(dir)
	requireNoError(t, err)
	requireNoError(t, s.SetLastOK("okta", day(1)))
	requireNoError(t, s.Save())
	requireNoError(t, s.Close())

	s, err = Open(dir)
	requireNoError(t, err)
	requireNoError(t, s.SetLastOK("github", day(2)))
	requireNoError(t, s.Save())
	requireNoError(t, s.Close())

	s, err = Open(dir)
	requireNoError(t, err)
	defer s.Close()
	okta, ok := s.LastOK("okta")
	if !ok {
		t.Fatal("okta lost its time")
	}
	assertTime(t, day(1), okta, "okta")
	github, ok := s.LastOK("github")
	if !ok {
		t.Fatal("github has no time")
	}
	assertTime(t, day(2), github, "github")
}
