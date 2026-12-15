package connector

import (
	"errors"
	"testing"
)

func TestOutput_AddGap(t *testing.T) {
	var out Output
	out.AddGap("zeta-log", CodeNotVisible)
	out.AddGap("alpha-log", CodeLimitReached)
	out.AddGap("zeta-log", CodePartial)
	if len(out.Gaps) != 2 {
		t.Fatalf("gaps %v", out.Gaps)
	}
	if out.Gaps[0].Reason != CodeNotVisible {
		t.Errorf("the first reason did not stay: %v", out.Gaps[0])
	}
	sorted := out.SortedGaps()
	if sorted[0].Name != "alpha-log" || sorted[1].Name != "zeta-log" {
		t.Errorf("sorted %v", sorted)
	}
	sorted[0].Name = "changed"
	if out.Gaps[1].Name == "changed" || out.Gaps[0].Name != "zeta-log" {
		t.Error("SortedGaps did not return a copy")
	}
}

func TestInput_Endpoint(t *testing.T) {
	in := Input{Endpoints: map[string]string{"api": "http://127.0.0.1:9/", "empty": ""}}
	if got := in.Endpoint("api", "https://api.corp.test"); got != "http://127.0.0.1:9" {
		t.Errorf("override: %q", got)
	}
	for _, name := range []string{"empty", "none"} {
		if got := in.Endpoint(name, "https://api.corp.test"); got != "https://api.corp.test" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestInput_List(t *testing.T) {
	in := Input{Settings: map[string]string{"regions": "us-east-1, eu-west-1,"}}
	wantStrings(t, in.List("regions"), []string{"us-east-1", "eu-west-1"})
	if len(in.List("none")) != 0 {
		t.Error("a missing setting should be an empty list")
	}
}

func TestEnv_NilSafe(t *testing.T) {
	var env Env
	if v, ok := env.Getenv("HOME"); v != "" || ok {
		t.Errorf("Getenv %q, %v", v, ok)
	}
	if p, ok := env.LookPath("acme-cli"); p != "" || ok {
		t.Errorf("LookPath %q, %v", p, ok)
	}
	if _, err := env.ReadFile("~/x"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("ReadFile: %v", err)
	}
	if _, err := env.Command(t.Context(), "acme-cli"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Command: %v", err)
	}
	if env.Logger() == nil {
		t.Error("Logger is nil")
	}
	env.Logger().Info("goes nowhere")
}

func TestEnv_UsesItsFunctions(t *testing.T) {
	env := Env{
		Vars: func(k string) (string, bool) { return "v-" + k, true },
		Path: func(f string) (string, error) {
			if f == "missing" {
				return "", errors.New("not found")
			}
			return "/bin/" + f, nil
		},
		Files: func(p string) ([]byte, error) { return []byte(p), nil },
	}
	if v, ok := env.Getenv("K"); v != "v-K" || !ok {
		t.Errorf("Getenv %q, %v", v, ok)
	}
	if p, ok := env.LookPath("acme-cli"); p != "/bin/acme-cli" || !ok {
		t.Errorf("LookPath %q, %v", p, ok)
	}
	if _, ok := env.LookPath("missing"); ok {
		t.Error("LookPath found a program that is not there")
	}
	if b, err := env.ReadFile("f"); string(b) != "f" || err != nil {
		t.Errorf("ReadFile %q, %v", b, err)
	}
}
