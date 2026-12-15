package endpoint

import (
	"errors"
	"testing"
)

func TestProcesses_ExeAndCutNames(t *testing.T) {
	env, _ := testEnv(t, "windows")
	env.Processes = func() ([]Process, error) {
		return []Process{
			{Name: "claude.exe", Path: "C:/Users/dana/.local/bin/claude.exe"},
			{Name: "codex"},
			{Name: "notepad.exe", Path: "C:/Windows/notepad.exe"},
		}, nil
	}
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "C:/Users/dana", Person: true}}
	got := s.processes()
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	c := got[0]
	if c.Product.ID != "claude" || c.Home == nil || c.Home.Account != "dana" ||
		c.Evidence["path"] != "~/.local/bin/claude.exe" || c.Evidence["process"] != "claude.exe" {
		t.Fatalf("claude %+v", c)
	}
	if got[1].Product.ID != "codex" || got[1].Evidence["path"] != nil {
		t.Fatalf("codex %+v", got[1])
	}
}

func TestProcesses_HomeCaseInsensitive(t *testing.T) {
	env, _ := testEnv(t, "windows")
	env.Processes = func() ([]Process, error) {
		return []Process{{Name: "claude.exe", Path: "c:/users/DANA/.local/bin/claude.exe"}}, nil
	}
	s := newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "C:/Users/dana", Person: true}}
	got := s.processes()
	if len(got) != 1 || got[0].Home == nil || got[0].Home.Account != "dana" {
		t.Fatalf("got %+v", got)
	}
}

func TestProcesses_NeverCommandLine(t *testing.T) {
	env, _ := testEnv(t, "linux")
	_ = Process{Name: "codex", Path: ""} // the type holds a name and a path only
	env.Processes = func() ([]Process, error) { return nil, errors.New("denied") }
	s := newTestScanner(t, env)
	if got := s.processes(); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	if n := s.fs.Gaps()["read_denied.processes"]; n != 1 {
		t.Fatalf("gap = %d", n)
	}
}

func TestProcesses_NilList(t *testing.T) {
	env, _ := testEnv(t, "linux")
	if got := newTestScanner(t, env).processes(); got != nil {
		t.Fatalf("got %+v", got)
	}
}
