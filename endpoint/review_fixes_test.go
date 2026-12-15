package endpoint

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/endpoint/internal/winreg"
	"github.com/trustabl/shadow-ai/schema"
)

const profileList = `HKLM\\SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion\\ProfileList\\`

func winEnvWithProfiles(t *testing.T, entries map[string]string) Env {
	t.Helper()
	env, _ := testEnv(t, "windows")
	var parts []string
	for sid, path := range entries {
		parts = append(parts, `"`+profileList+sid+`": {"ProfileImagePath": "`+path+`"}`)
	}
	sort.Strings(parts)
	reg, err := winreg.LoadFake([]byte("{" + strings.Join(parts, ",") + "}"))
	if err != nil {
		t.Fatal(err)
	}
	env.Registry = reg
	return env
}

func TestHomes_CurrentFoundByPath(t *testing.T) {
	env := winEnvWithProfiles(t, map[string]string{
		"S-1-5-21-1-1001": `C:\\Users\\dana.CORP`,
		"S-1-5-21-1-1002": `C:\\Users\\lee`,
	})
	env.Elevated = false
	env.Current = Home{Account: "dana", Path: "C:/Users/dana.CORP", Person: true}
	homes, persons, others := listHomes(env, newTestFS(env))
	if others != 1 || len(homes) != 1 || persons != 2 {
		t.Fatalf("homes %v persons %d others %d", accounts(homes), persons, others)
	}
	// The same folder spelled with other case is still the current home.
	env.Current.Path = "c:/users/DANA.corp"
	if _, _, others := listHomes(env, newTestFS(env)); others != 1 {
		t.Errorf("case-folded path: others %d", others)
	}
}

func TestHomes_NetworkProfileNotRead(t *testing.T) {
	env := winEnvWithProfiles(t, map[string]string{
		"S-1-5-21-1-1001": `C:\\Users\\dana`,
		"S-1-5-21-1-1002": `\\\\files01\\profiles\\lee`,
	})
	homes, persons, others := listHomes(env, newTestFS(env))
	if len(homes) != 1 || homes[0].Account != "dana" || persons != 1 || others != 1 {
		t.Fatalf("elevated: homes %v persons %d others %d", accounts(homes), persons, others)
	}
	env.Elevated = false
	env.Current = Home{Account: "dana", Path: "C:/Users/dana", Person: true}
	homes, _, others = listHomes(env, newTestFS(env))
	if len(homes) != 1 || others != 1 {
		t.Fatalf("not elevated: homes %v others %d", accounts(homes), others)
	}
}

func scanOK(t *testing.T, o Options) *Result {
	t.Helper()
	res, err := Scan(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestScan_PersonAccountsCountHomesWithItems(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.codex/config.toml": "model = \"x\"\n",
		"home/lee/":                    "",
	})
	o := scanOpts(t, env)
	o.Person = "p@corp.test"
	res := scanOK(t, o)
	if res.PersonAccounts != 1 {
		t.Fatalf("PersonAccounts = %d", res.PersonAccounts)
	}
	out, err := BuildReport(res, reportOpts())
	if err != nil {
		t.Fatal(err)
	}
	agents := 0
	for _, ob := range out.Report.Observations {
		if ob.Kind == schema.KindAgent {
			agents++
			if ob.Person != "p@corp.test" {
				t.Errorf("agent %s has person %q", ob.Name, ob.Person)
			}
		}
	}
	if agents == 0 {
		t.Fatal("no agent in the report")
	}

	writeTree(t, root, map[string]string{"home/lee/.codex/config.toml": "model = \"y\"\n"})
	if res = scanOK(t, o); res.PersonAccounts != 2 {
		t.Errorf("both homes with items: PersonAccounts = %d", res.PersonAccounts)
	}

	o.Deadline = time.Nanosecond
	if res = scanOK(t, o); res.PersonAccounts != 2 || res.Gaps[schema.GapScanDeadline] == 0 {
		t.Errorf("ran out of time: PersonAccounts = %d gaps %v", res.PersonAccounts, res.Gaps)
	}
}

func TestScan_CancelledStillClaimsOwners(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{"home/dana/": "", "home/lee/": ""})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := Scan(ctx, scanOpts(t, env))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Homes) < 2 {
		t.Fatalf("homes %+v", res.Homes)
	}
	for _, h := range res.Homes {
		if h.Person && h.Owner.Via == "" {
			t.Errorf("%s has no owner claim", h.Account)
		}
	}
	if res.Gaps[schema.GapScanDeadline] == 0 {
		t.Errorf("gaps %v", res.Gaps)
	}
}

func TestHomeOf_CaseFoldsOnlyWhereTheFileSystemDoes(t *testing.T) {
	env, _ := testEnv(t, "linux")
	s := newTestScanner(t, env)
	s.homes = []Home{
		{Account: "dana", Path: "/home/dana", Person: true},
		{Account: "Dana", Path: "/home/Dana", Person: true},
	}
	if h := s.homeOf("/home/Dana/.local/bin/x"); h == nil || h.Account != "Dana" {
		t.Errorf("got %+v", h)
	}
	if h := s.homeOf("/home/DANA/x"); h != nil {
		t.Errorf("a different case is a different folder on Linux: %+v", h)
	}
	env.OS = "darwin"
	s = newTestScanner(t, env)
	s.homes = []Home{{Account: "dana", Path: "/Users/dana", Person: true}}
	if h := s.homeOf("/users/DANA/x"); h == nil {
		t.Error("macOS ignores case")
	}
}

func TestProcesses_PathOutsideHomesAndProgramFolders(t *testing.T) {
	env, _ := testEnv(t, "linux")
	env.Processes = func() ([]Process, error) {
		return []Process{
			{Name: "codex", Path: "/srv/people/lee/bin/codex"},
			{Name: "codex", Path: "/usr/bin/codex"},
		}, nil
	}
	s := newTestScanner(t, env)
	s.homes = danaHome()
	got := s.processes()
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	var withPath, without int
	for _, f := range got {
		if f.Evidence["path"] == nil {
			without++
		} else if f.Evidence["path"] == "/usr/bin/codex" {
			withPath++
		} else {
			t.Errorf("unexpected path in %v", f.Evidence)
		}
	}
	if withPath != 1 || without != 1 {
		t.Errorf("with %d without %d: %+v", withPath, without, got)
	}
}

func TestProcesses_WindowsProgramFolders(t *testing.T) {
	env, _ := testEnv(t, "windows")
	env.Processes = func() ([]Process, error) {
		return []Process{
			{Name: "codex.exe", Path: `c:\program files\Codex\codex.exe`},
			{Name: "codex.exe", Path: "D:/people/lee/codex.exe"},
		}, nil
	}
	s := newTestScanner(t, env)
	got := s.processes()
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, f := range got {
		p, _ := f.Evidence["path"].(string)
		if strings.Contains(p, "lee") {
			t.Errorf("a person's folder kept: %v", f.Evidence)
		}
	}
	if got[0].Evidence["path"] == nil && got[1].Evidence["path"] == nil {
		t.Error("the Program Files path was dropped")
	}
}

func TestParts_FrontmatterNotClosedInHeadCountsCap(t *testing.T) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{
		"home/dana/.claude/skills/long/SKILL.md": "---\nname: long\n" + strings.Repeat("note: padding padding padding\n", 4000),
	})
	s := newTestScanner(t, env)
	s.homes = danaHome()
	ps, _, _, _ := s.agentParts()
	if findPart(ps, "part_type", "skill") == nil {
		t.Errorf("the part was dropped: %+v", ps)
	}
	if n := s.fs.Gaps()[schema.GapSkippedCap]; n != 1 {
		t.Errorf("skipped_cap = %d", n)
	}
}

func TestReport_NotCoveredKeepsPartialCodes(t *testing.T) {
	res := baseResult()
	res.Complete = false
	for i := 0; i < 80; i++ {
		res.Gaps[fmt.Sprintf("a-gap-%02d", i)] = 1
	}
	res.Gaps["zz-last"] = 1
	res.Gaps[schema.GapScanDeadline] = 1
	res.Gaps[schema.GapSkippedCap] = 2
	res.Gaps["read_denied.config"] = 1
	out, err := BuildReport(res, reportOpts())
	if err != nil {
		t.Fatal(err)
	}
	got := *out.Report.NotCovered
	if len(got) != maxNotCovered {
		t.Fatalf("len %d", len(got))
	}
	if !sort.StringsAreSorted(got) {
		t.Error("not sorted")
	}
	have := map[string]bool{}
	for _, c := range got {
		have[c] = true
	}
	for _, c := range []string{schema.GapScanDeadline, schema.GapSkippedCap, "read_denied.config"} {
		if !have[c] {
			t.Errorf("%s was cut", c)
		}
	}
}
