package endpoint

import (
	"testing"

	"github.com/trustabl/shadow-ai/endpoint/internal/winreg"
)

func accounts(hs []Home) []string {
	var out []string
	for _, h := range hs {
		out = append(out, h.Account)
	}
	return out
}

func linuxTree(t *testing.T) (Env, *scanner) {
	env, root := testEnv(t, "linux")
	writeTree(t, root, map[string]string{"home/dana/": "", "home/lee/": "", "root/": ""})
	return env, newTestScanner(t, env)
}

func TestHomes_ElevatedLinux(t *testing.T) {
	env, s := linuxTree(t)
	homes, persons, others := listHomes(env, s.fs)
	if len(homes) != 3 || persons != 2 || others != 0 {
		t.Fatalf("homes %v persons %d others %d", accounts(homes), persons, others)
	}
	for _, h := range homes {
		if (h.Account == "root") == h.Person {
			t.Errorf("%s Person = %v", h.Account, h.Person)
		}
		if h.Account == "root" && h.Path != "/root" {
			t.Errorf("root path %q", h.Path)
		}
	}
}

// A scan that is not elevated reads only the current home. Every other home
// is counted as not read, root's too (it can hold tools), and root is still
// not a person.
func TestHomes_NotElevated(t *testing.T) {
	env, s := linuxTree(t)
	env.Elevated = false
	homes, persons, others := listHomes(env, s.fs)
	if len(homes) != 1 || homes[0].Account != "dana" || persons != 2 || others != 2 {
		t.Fatalf("homes %v persons %d others %d", accounts(homes), persons, others)
	}
}

func TestHomes_Darwin(t *testing.T) {
	env, root := testEnv(t, "darwin")
	writeTree(t, root, map[string]string{"Users/dana/": "", "Users/Shared/": "", "Users/.localized": "x"})
	s := newTestScanner(t, env)
	homes, persons, _ := listHomes(env, s.fs)
	if len(homes) != 1 || homes[0].Account != "dana" || homes[0].Path != "/Users/dana" || persons != 1 {
		t.Fatalf("homes %v", accounts(homes))
	}
}

func TestHomes_WindowsProfileListSpellings(t *testing.T) {
	env, _ := testEnv(t, "windows")
	const pl = `HKLM\\SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion\\ProfileList\\`
	reg, err := winreg.LoadFake([]byte(`{
	  "` + pl + `S-1-5-18": {"ProfileImagePath": "%systemroot%\\system32\\config\\systemprofile"},
	  "` + pl + `S-1-5-21-1-1001": {"ProfileImagePath": "%SystemDrive%\\Users\\Dana\\"},
	  "` + pl + `S-1-12-1-2": {"ProfileImagePath": "C:\\Users\\lee"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	env.Registry = reg
	s := newTestScanner(t, env)
	homes, persons, _ := listHomes(env, s.fs)
	if len(homes) != 2 || persons != 2 {
		t.Fatalf("homes %v", homes)
	}
	want := []Home{
		{Account: "Dana", Path: "C:/Users/Dana", SID: "S-1-5-21-1-1001", Person: true},
		{Account: "lee", Path: "C:/Users/lee", SID: "S-1-12-1-2", Person: true},
	}
	for _, w := range want {
		found := false
		for _, h := range homes {
			if h == w {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %+v in %+v", w, homes)
		}
	}
}
