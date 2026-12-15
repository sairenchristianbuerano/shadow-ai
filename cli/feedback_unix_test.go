//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/feedback"
)

func TestFeedback_RefusesALinkedFile(t *testing.T) {
	d, stateDir, work := feedbackDeps(t)
	if err := feedback.Save(stateDir, savedRecord()); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "elsewhere.txt")
	if err := os.WriteFile(target, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(work, "trustabl-discover-feedback")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(folder, "okta-2026-12-15.log")); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runDeps(d, "feedback", "okta")
	if code == 0 || !strings.Contains(errOut, "is not a plain file") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if raw, _ := os.ReadFile(target); string(raw) != "mine" {
		t.Error("the link's target was written")
	}
}

func TestFeedback_RefusesALinkedFolder(t *testing.T) {
	d, _, work := feedbackDeps(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(work, "trustabl-discover-feedback")); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runDeps(d, "feedback", "okta")
	if code == 0 || !strings.Contains(errOut, "is not a folder") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Errorf("the link's target holds %v", entries)
	}
}

func TestFeedback_FileIsPrivate(t *testing.T) {
	d, _, work := feedbackDeps(t)
	if code, _, errOut := runDeps(d, "feedback", "code"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	folder := filepath.Join(work, "trustabl-discover-feedback")
	if info, err := os.Stat(folder); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("folder %v %v", info, err)
	}
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		if info, err := e.Info(); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("file %s mode %v %v", e.Name(), info, err)
		}
	}
}
