package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestDefaultDir(t *testing.T) {
	base, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no user config folder here: %v", err)
	}
	got, err := DefaultDir()
	requireNoError(t, err)
	assertEqual(t, filepath.Join(base, "trustabl-discover"), got, "default dir")
}

func TestOpen_MakesFolderAndStartsEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	s, err := Open(dir)
	requireNoError(t, err)
	fi, err := os.Stat(dir)
	requireNoError(t, err)
	if !fi.IsDir() {
		t.Error("the state folder is not a folder")
	}
	for name, tbl := range map[string]idTable{"agents": s.agents, "devices": s.devices} {
		if len(tbl.ids) != 0 || len(tbl.keys) != 0 {
			t.Errorf("%s: not empty", name)
		}
	}
	requireNoError(t, s.Close())
	requireNoError(t, s.Close())
}

func TestOpen_PathIsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	requireNoError(t, os.WriteFile(path, []byte("x"), 0o600))
	if s, err := Open(path); err == nil {
		s.Close()
		t.Error("a file was taken for a folder")
	}
	if s, err := Open(""); err == nil {
		s.Close()
		t.Error("an empty path was accepted")
	}
}

func TestOpen_KeepsIDsAcrossRuns(t *testing.T) {
	dir := t.TempDir()

	s, err := Open(dir)
	requireNoError(t, err)
	dev1, err := s.IdentifyDevices(day(0), []Record{rec(uuidKey)})
	requireNoError(t, err)
	ag1, err := s.IdentifyAgents(day(0), []Record{rec(sigKey)})
	requireNoError(t, err)
	requireNoError(t, s.Save())
	requireNoError(t, s.Close())

	s, err = Open(dir)
	requireNoError(t, err)
	defer s.Close()
	dev2, err := s.IdentifyDevices(day(5), []Record{rec(serialKey, uuidKey)})
	requireNoError(t, err)
	ag2, err := s.IdentifyAgents(day(5), []Record{rec(sigKey, platformKey)})
	requireNoError(t, err)

	assertEqual(t, dev1[0].ID, dev2[0].ID, "device id")
	assertEqual(t, ag1[0].ID, ag2[0].ID, "agent id")
	assertTime(t, day(0), dev2[0].FirstSeen, "device first seen")
	assertTime(t, day(0), ag2[0].FirstSeen, "agent first seen")
}

// filled is a state holding a bit of everything.
func filled(t *testing.T, s *State) {
	t.Helper()
	_, err := s.IdentifyDevices(day(0), []Record{rec(serialKey)})
	requireNoError(t, err)
	_, err = s.IdentifyAgents(day(0), []Record{rec(sigKey, platformKey), {Keys: []string{oauthKey}, FirstSeen: day(-3)}})
	requireNoError(t, err)
	requireNoError(t, s.MarkAnnounced("okta"))
	requireNoError(t, s.SetLastOK("okta", day(1)))
	requireNoError(t, s.MarkSkipped("slack"))
}

func TestSave_Format(t *testing.T) {
	s := New()
	filled(t, s)
	got, err := s.encode()
	requireNoError(t, err)

	platformID, oauthID := schema.AgentID(platformKey), schema.AgentID(oauthKey)
	agents := []string{
		fmt.Sprintf(`    {
      "id": %q,
      "key": %q,
      "first_seen": "2026-12-01T09:00:00Z",
      "keys": [
        %q,
        %q
      ]
    }`, platformID, platformKey, platformKey, sigKey),
		fmt.Sprintf(`    {
      "id": %q,
      "key": %q,
      "first_seen": "2026-11-28T09:00:00Z",
      "keys": [
        %q
      ]
    }`, oauthID, oauthKey, oauthKey),
	}
	if oauthID < platformID {
		agents[0], agents[1] = agents[1], agents[0]
	}
	want := fmt.Sprintf(`{
  "version": 1,
  "agents": [
%s
  ],
  "devices": [
    {
      "id": %q,
      "key": %q,
      "first_seen": "2026-12-01T09:00:00Z",
      "keys": [
        %q
      ]
    }
  ],
  "connectors": {
    "okta": {
      "announced": true,
      "last_ok": "2026-12-02T09:00:00Z"
    },
    "slack": {
      "skipped": true
    }
  }
}
`, strings.Join(agents, ",\n"), schema.DeviceID(serialKey), serialKey, serialKey)
	assertEqual(t, want, string(got), "encoded state")

	empty, err := New().encode()
	requireNoError(t, err)
	assertEqual(t, "{\n  \"version\": 1,\n  \"agents\": [],\n  \"devices\": [],\n  \"connectors\": {}\n}\n", string(empty), "empty state")
}

func readState(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, stateName))
	requireNoError(t, err)
	return data
}

func TestSave_RoundTripKeepsBytes(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	requireNoError(t, err)
	filled(t, s)
	requireNoError(t, s.Save())
	first := readState(t, dir)
	requireNoError(t, s.Close())

	s, err = Open(dir)
	requireNoError(t, err)
	requireNoError(t, s.Save())
	requireNoError(t, s.Close())
	assertEqual(t, string(first), string(readState(t, dir)), "state file")
}

func TestSave_SameInputsSameBytes(t *testing.T) {
	run := func(devices, agents []Record) []byte {
		dir := t.TempDir()
		s, err := Open(dir)
		requireNoError(t, err)
		_, err = s.IdentifyDevices(day(0), devices)
		requireNoError(t, err)
		_, err = s.IdentifyAgents(day(0), agents)
		requireNoError(t, err)
		requireNoError(t, s.MarkAnnounced("okta"))
		requireNoError(t, s.MarkSkipped("slack"))
		requireNoError(t, s.Save())
		requireNoError(t, s.Close())
		return readState(t, dir)
	}
	devices := []Record{rec(serialKey), rec(mdmKey, uuidKey)}
	agents := []Record{rec(sigKey, platformKey), rec(oauthKey), rec(entraKey, toolKey(1))}
	a := run(devices, agents)
	b := run(
		[]Record{devices[1], devices[0]},
		[]Record{agents[2], agents[0], agents[1]},
	)
	assertEqual(t, string(a), string(b), "state file")
}

func TestOpen_RefusesBadFile(t *testing.T) {
	entry := func(id, key, first string, keys ...string) string {
		quoted := make([]string, len(keys))
		for i, k := range keys {
			quoted[i] = fmt.Sprintf("%q", k)
		}
		return fmt.Sprintf(`{"id":%q,"key":%q,"first_seen":%q,"keys":[%s]}`, id, key, first, strings.Join(quoted, ","))
	}
	file := func(agents string) string {
		return `{"version":1,"agents":[` + agents + `],"devices":[],"connectors":{}}`
	}
	const first = "2026-12-01T09:00:00Z"
	good := entry(schema.AgentID(oauthKey), oauthKey, first, oauthKey)

	cases := []struct {
		name, body, says string
	}{
		{"not json", `{`, "not a valid state file"},
		{"newer version", `{"version":2}`, "newer version"},
		{"no version", `{"version":0}`, "version"},
		{"stray field", `{"version":1,"agents":[],"devices":[],"connectors":{},"extra":1}`, "does not know"},
		{"wrong id", file(entry(schema.AgentID(platformKey), oauthKey, first, oauthKey)), "agents[0]"},
		{"key in two entries", file(
			entry(schema.AgentID(platformKey), platformKey, first, platformKey, sigKey) + "," +
				entry(schema.AgentID(oauthKey), oauthKey, first, oauthKey, sigKey)), "agents[1]"},
		{"device key in agents", file(entry(schema.AgentID(serialKey), serialKey, first, serialKey)), "agents[0]"},
		{"fraction of a second", file(entry(schema.AgentID(oauthKey), oauthKey, "2026-12-01T09:00:00.5Z", oauthKey)), "agents[0].first_seen"},
		{"wrong spelling", file(entry(schema.AgentID(oauthKey), oauthKey, "2026-12-01 09:00:00", oauthKey)), "agents[0].first_seen"},
		{"zero time", file(entry(schema.AgentID(oauthKey), oauthKey, "0001-01-01T00:00:00Z", oauthKey)), "agents[0].first_seen"},
		{"id twice", file(good + "," + good), "agents[1]"},
		{"bad connector", `{"version":1,"agents":[],"devices":[],"connectors":{"Okta":{"announced":true}}}`, "connectors[0]"},
		{"bad last ok", `{"version":1,"agents":[],"devices":[],"connectors":{"okta":{"last_ok":"yesterday"}}}`, "connectors[0].last_ok"},
		{"trailing bytes", file(good) + "x", "not a valid state file"},
		{"wrong type", `{"version":1,"agents":"none"}`, "not a valid state file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			requireNoError(t, os.WriteFile(filepath.Join(dir, stateName), []byte(c.body), 0o600))
			for attempt := 1; attempt <= 2; attempt++ {
				s, err := Open(dir)
				if err == nil {
					s.Close()
					t.Fatalf("attempt %d: the file was accepted", attempt)
				}
				if errors.Is(err, ErrLocked) {
					t.Fatalf("attempt %d: the lock was not released", attempt)
				}
				msg := err.Error()
				if !strings.HasPrefix(msg, "state: ") {
					t.Errorf("message does not start with the package name: %s", msg)
				}
				if !strings.Contains(msg, c.says) {
					t.Errorf("message does not say %q: %s", c.says, msg)
				}
				for _, secret := range []string{"dana@corp.test", "cdcd", "claude-code", "copilot"} {
					if strings.Contains(msg, secret) {
						t.Errorf("message holds a value from the file: %s", msg)
					}
				}
			}
		})
	}
}

func TestOpen_RefusesBigFile(t *testing.T) {
	old := maxStateBytes
	maxStateBytes = 64
	t.Cleanup(func() { maxStateBytes = old })

	dir := t.TempDir()
	body := strings.Repeat(" ", 63) + "{"
	requireNoError(t, os.WriteFile(filepath.Join(dir, stateName), []byte(body+" "), 0o600))
	if s, err := Open(dir); err == nil {
		s.Close()
		t.Fatal("a file over the limit was read")
	} else if !strings.HasPrefix(err.Error(), "state: ") || !strings.Contains(err.Error(), "too big") {
		t.Errorf("unexpected message: %v", err)
	}
}

func TestOpen_StateFileIsAFolder(t *testing.T) {
	dir := t.TempDir()
	requireNoError(t, os.Mkdir(filepath.Join(dir, stateName), 0o700))
	if s, err := Open(dir); err == nil {
		s.Close()
		t.Fatal("a folder was read as the state file")
	}
}

func TestSave_InMemoryAndClosed(t *testing.T) {
	if err := New().Save(); err == nil {
		t.Error("a state held in memory was saved")
	}
	s, err := Open(t.TempDir())
	requireNoError(t, err)
	requireNoError(t, s.Close())
	if err := s.Save(); err == nil {
		t.Error("a closed state was saved")
	}
}

func TestSave_FailedRenameKeepsOldState(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	requireNoError(t, err)
	defer s.Close()
	requireNoError(t, s.MarkAnnounced("okta"))
	requireNoError(t, s.Save())
	old := readState(t, dir)

	beforeRename = func() error { return errors.New("stop here") }
	t.Cleanup(func() { beforeRename = nil })
	requireNoError(t, s.MarkAnnounced("github"))
	if err := s.Save(); err == nil {
		t.Fatal("the save did not fail")
	}
	assertEqual(t, string(old), string(readState(t, dir)), "state file")
	if _, err := os.Stat(filepath.Join(dir, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the temp file is still there: %v", err)
	}
}

func TestState_ConcurrentUse(t *testing.T) {
	s := New()
	const workers, rounds = 8, 100
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			own := fmt.Sprintf("worker-%d", w)
			for r := range rounds {
				if err := s.SetLastOK(own, day(r)); err != nil {
					t.Error(err)
					return
				}
				if _, ok := s.LastOK(own); !ok {
					t.Error("a time just set reads back missing")
				}
				if err := s.SetLastOK("shared", day(r)); err != nil {
					t.Error(err)
					return
				}
				if err := s.MarkAnnounced(own); err != nil {
					t.Error(err)
					return
				}
				if !s.Announced(own) {
					t.Error("a connector just announced reads back as not")
				}
				if err := s.MarkAnnounced("shared"); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()

	var announced []string
	for w := range workers {
		own := fmt.Sprintf("worker-%d", w)
		if !s.Announced(own) {
			t.Errorf("%s is not announced", own)
		}
		at, ok := s.LastOK(own)
		if !ok {
			t.Errorf("%s has no time", own)
			continue
		}
		assertTime(t, day(rounds-1), at, own)
		announced = append(announced, own)
	}
	if !s.Announced("shared") {
		t.Error("shared is not announced")
	}
	if at, ok := s.LastOK("shared"); !ok || at.Before(day(0)) || at.After(day(rounds-1)) {
		t.Errorf("shared holds a time nobody set: %v %v", at, ok)
	}
	if len(announced) != workers || !slices.IsSorted(announced) {
		t.Errorf("unexpected workers: %v", announced)
	}
}
