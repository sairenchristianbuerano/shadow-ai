package connectortest

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/trustabl/shadow-ai/connector"
)

func TestFake_RecordsInputs(t *testing.T) {
	f := NewFake("acme")
	if err := connector.CheckInfo(f.Info()); err != nil {
		t.Fatalf("NewFake info: %v", err)
	}
	in := Input(map[string]string{"base_url": "https://acme.corp.test"}, map[string]string{"token": "secret-value"})
	out, err := f.Sync(context.Background(), in)
	if err != nil || out == nil || out.Read != 1 {
		t.Fatalf("default sync = %+v, %v", out, err)
	}
	// A runner wipes the job's map when the pass ends.
	clear(in.Credential)
	clear(in.Settings)
	got := f.Inputs()
	if len(got) != 1 || got[0].Credential["token"] != "secret-value" || got[0].Settings["base_url"] == "" {
		t.Fatalf("inputs = %+v", got)
	}
	got[0].Credential["token"] = "changed"
	if f.Inputs()[0].Credential["token"] != "secret-value" {
		t.Fatal("Inputs must return its own copy")
	}
}

func TestFake_Funcs(t *testing.T) {
	f := NewFake("acme")
	av, err := f.Detect(context.Background(), connector.Env{})
	if err != nil || av.Detected {
		t.Fatalf("default detect = %+v, %v", av, err)
	}
	f.DetectFunc = func(context.Context, connector.Env) (connector.Availability, error) {
		return connector.Availability{Detected: true}, nil
	}
	f.SyncFunc = func(context.Context, connector.Input) (*connector.Output, error) {
		return nil, errors.New("boom")
	}
	if av, _ := f.Detect(context.Background(), connector.Env{}); !av.Detected {
		t.Fatal("DetectFunc not used")
	}
	if _, err := f.Sync(context.Background(), Input(nil, nil)); err == nil {
		t.Fatal("SyncFunc not used")
	}
	if len(f.Inputs()) != 1 {
		t.Fatal("a failed sync still records its input")
	}
}

func TestInput(t *testing.T) {
	in := Input(nil, nil)
	if !in.Now.Equal(Now) || in.Client == nil || in.Run == nil || in.Log == nil {
		t.Fatalf("input = %+v", in)
	}
	if len(in.Run.ReposWithAgents()) != 0 {
		t.Fatal("the view must be empty")
	}
}

func TestFakeEnv(t *testing.T) {
	env := FakeEnv{
		GOOS: "linux", Home: "/home/dana",
		Vars:   map[string]string{"ACME_TOKEN": "x"},
		Path:   map[string]string{"acme": "/usr/bin/acme"},
		Files:  map[string][]byte{"/home/dana/.acme": []byte("cfg")},
		Output: map[string][]byte{"acme whoami --json": []byte(`{}`)},
	}.Env()
	if env.GOOS != "linux" || env.Home != "/home/dana" {
		t.Fatalf("env = %+v", env)
	}
	if v, ok := env.Getenv("ACME_TOKEN"); !ok || v != "x" {
		t.Fatal("Getenv")
	}
	if _, ok := env.Getenv("NOPE"); ok {
		t.Fatal("Getenv must miss")
	}
	if p, ok := env.LookPath("acme"); !ok || p != "/usr/bin/acme" {
		t.Fatal("LookPath")
	}
	if _, ok := env.LookPath("nope"); ok {
		t.Fatal("LookPath must miss")
	}
	if b, err := env.ReadFile("/home/dana/.acme"); err != nil || string(b) != "cfg" {
		t.Fatal("ReadFile")
	}
	if _, err := env.ReadFile("/nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadFile miss = %v", err)
	}
	if b, err := env.Command(context.Background(), "acme", "whoami", "--json"); err != nil || string(b) != `{}` {
		t.Fatal("Command")
	}
	if _, err := env.Command(context.Background(), "acme", "other"); err == nil {
		t.Fatal("Command must fail when there is no output")
	}
	if env.Client == nil || env.Log == nil {
		t.Fatal("Client and Log must be set")
	}
}

func TestView(t *testing.T) {
	v := View{
		Repos:     []string{"github.com/acme/agents"},
		Hosts:     []string{"api.corp.test"},
		Platforms: map[string][]string{"acme": {"agt-1"}},
		SyncedIDs: map[string]bool{"acme": true},
	}
	if got := v.ReposWithAgents(); len(got) != 1 || got[0] != "github.com/acme/agents" {
		t.Fatalf("repos = %v", got)
	}
	if got := v.HostsSeen(); len(got) != 1 {
		t.Fatalf("hosts = %v", got)
	}
	if got := v.PlatformIDs("acme"); len(got) != 1 || got[0] != "agt-1" {
		t.Fatalf("ids = %v", got)
	}
	if len(v.PlatformIDs("other")) != 0 {
		t.Fatal("unknown platform must be empty")
	}
	if !v.Synced("acme") || v.Synced("other") {
		t.Fatal("synced")
	}
	v.ReposWithAgents()[0] = "changed"
	if v.Repos[0] != "github.com/acme/agents" {
		t.Fatal("View must copy out")
	}
}
