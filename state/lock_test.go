package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLock_SecondOpenInOneProcess(t *testing.T) {
	dir := t.TempDir()
	first, err := Open(dir)
	requireNoError(t, err)

	second, err := Open(dir)
	if err == nil {
		second.Close()
		t.Fatal("a second open of a held folder worked")
	}
	if !errors.Is(err, ErrLocked) {
		t.Errorf("want ErrLocked, got %v", err)
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("the message does not name the folder: %v", err)
	}

	requireNoError(t, first.Close())
	again, err := Open(dir)
	requireNoError(t, err)
	requireNoError(t, again.Close())
}

func TestLock_OtherProcess(t *testing.T) {
	dir := t.TempDir()
	cmd := startChild(t, "hold", dir)

	if s, err := Open(dir); err == nil {
		s.Close()
		t.Fatal("open worked while another process held the folder")
	} else if !errors.Is(err, ErrLocked) {
		t.Fatalf("want ErrLocked, got %v", err)
	}

	requireNoError(t, cmd.Process.Kill())
	_ = cmd.Wait()
	s := openEventually(t, dir)
	requireNoError(t, s.Close())
}

func TestSave_CrashLeavesOldState(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	requireNoError(t, err)
	requireNoError(t, s.MarkAnnounced("okta"))
	requireNoError(t, s.Save())
	requireNoError(t, s.Close())

	cmd := startChild(t, "crash", dir)
	requireNoError(t, cmd.Process.Kill())
	_ = cmd.Wait()
	if _, err := os.Stat(filepath.Join(dir, tempName)); err != nil {
		t.Fatalf("the crashed save left no temp file, so the test proves nothing: %v", err)
	}

	s = openEventually(t, dir)
	defer s.Close()
	if !s.Announced("okta") {
		t.Error("the old state was lost")
	}
	if s.Announced("child") {
		t.Error("the unfinished save showed up")
	}
	requireNoError(t, s.MarkAnnounced("github"))
	requireNoError(t, s.Save())
	if _, err := os.Stat(filepath.Join(dir, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the temp file is still there: %v", err)
	}
}
