package detecttest_test

import (
	"context"
	"testing"

	"github.com/trustabl/shadow-ai/detect/detecttest"
)

func TestMachine_MapsEveryField(t *testing.T) {
	m := detecttest.Machine{
		GOOS:      "linux",
		Home:      "/home/dana",
		Vars:      map[string]string{"A": "1"},
		Path:      map[string]string{"gh": "/usr/bin/gh"},
		Files:     map[string][]byte{"/f": []byte("x")},
		Output:    map[string][]byte{"gh auth status": []byte("ok")},
		Apps:      []string{"Slack"},
		Processes: []string{"n8n"},
		Elevated:  true,
	}.Machine()
	if m.GOOS != "linux" || m.Home != "/home/dana" || !m.Elevated {
		t.Fatalf("machine = %+v", m)
	}
	if v, ok := m.Getenv("A"); !ok || v != "1" {
		t.Errorf("Getenv A = %q %v", v, ok)
	}
	if _, ok := m.Getenv("B"); ok {
		t.Error("Getenv B found")
	}
	if p, err := m.LookPath("gh"); err != nil || p != "/usr/bin/gh" {
		t.Errorf("LookPath = %q %v", p, err)
	}
	if _, err := m.LookPath("az"); err == nil {
		t.Error("LookPath az found")
	}
	if !m.Exists("/f") || m.Exists("/g") {
		t.Error("Exists is wrong")
	}
	if b, err := m.ReadFile("/f"); err != nil || string(b) != "x" {
		t.Errorf("ReadFile = %q %v", b, err)
	}
	if _, err := m.ReadFile("/g"); err == nil {
		t.Error("ReadFile /g found")
	}
	if b, err := m.Run(context.Background(), "gh", "auth", "status"); err != nil || string(b) != "ok" {
		t.Errorf("Run = %q %v", b, err)
	}
	if _, err := m.Run(context.Background(), "gh"); err == nil {
		t.Error("Run with no output set did not fail")
	}
	if a, err := m.Apps(); err != nil || len(a) != 1 || a[0] != "Slack" {
		t.Errorf("Apps = %v %v", a, err)
	}
	if p, err := m.Processes(); err != nil || len(p) != 1 || p[0] != "n8n" {
		t.Errorf("Processes = %v %v", p, err)
	}
}
