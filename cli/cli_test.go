package cli

import (
	"bytes"
	"strings"
	"testing"
)

func run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRun_Version(t *testing.T) {
	code, out, errOut := run("version")
	if code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if errOut != "" {
		t.Errorf("stderr not empty: %q", errOut)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3: %q", len(lines), out)
	}
	for i, prefix := range []string{"Trustabl Discover ", "commit: ", "built:  "} {
		if !strings.HasPrefix(lines[i], prefix) {
			t.Errorf("line %d %q lacks prefix %q", i, lines[i], prefix)
			continue
		}
		if strings.TrimSpace(strings.TrimPrefix(lines[i], prefix)) == "" {
			t.Errorf("line %d has an empty value: %q", i, lines[i])
		}
	}
}

func TestRun_VersionFlag(t *testing.T) {
	_, want, _ := run("version")
	code, out, errOut := run("--version")
	if code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if out != want {
		t.Errorf("stdout %q, want %q", out, want)
	}
	if errOut != "" {
		t.Errorf("stderr not empty: %q", errOut)
	}
}

func TestRun_NoArgsPrintsHelp(t *testing.T) {
	code, out, errOut := run()
	if code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if !strings.Contains(out, "Usage:") || !strings.Contains(out, "version") {
		t.Errorf("help text missing Usage or version: %q", out)
	}
	if errOut != "" {
		t.Errorf("stderr not empty: %q", errOut)
	}
}

func TestRun_Help(t *testing.T) {
	code, out, errOut := run("--help")
	if code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if !strings.Contains(out, "Usage:") {
		t.Errorf("help text missing Usage: %q", out)
	}
	if errOut != "" {
		t.Errorf("stderr not empty: %q", errOut)
	}
}

func TestRun_UnknownCommand(t *testing.T) {
	code, out, errOut := run("verison")
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out != "" {
		t.Errorf("stdout not empty: %q", out)
	}
	for _, want := range []string{`unknown command "verison"`, "Did you mean this?", "\tversion\n", `Run "trustabl-discover --help" for usage.`} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr %q lacks %q", errOut, want)
		}
	}
}

func TestRun_UnknownFlag(t *testing.T) {
	code, out, errOut := run("--verson")
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out != "" {
		t.Errorf("stdout not empty: %q", out)
	}
	if !strings.Contains(errOut, "unknown flag: --verson") {
		t.Errorf("stderr %q lacks the unknown flag message", errOut)
	}
}

func TestRun_VersionRejectsArgs(t *testing.T) {
	code, out, errOut := run("version", "extra")
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out != "" {
		t.Errorf("stdout not empty: %q", out)
	}
	if errOut == "" {
		t.Error("stderr is empty")
	}
}

func TestRun_HelpCommand(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"help", "version"}, {"version", "--help"}} {
		code, out, errOut := run(args...)
		if code != 0 {
			t.Errorf("%v: exit %d, want 0", args, code)
		}
		if !strings.Contains(out, "Usage:") {
			t.Errorf("%v: help text missing Usage: %q", args, out)
		}
		if errOut != "" {
			t.Errorf("%v: stderr not empty: %q", args, errOut)
		}
	}
}

func TestRun_HelpUnknownTopic(t *testing.T) {
	code, out, errOut := run("help", "nope")
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out != "" {
		t.Errorf("stdout not empty: %q", out)
	}
	if !strings.Contains(errOut, `unknown help topic "nope"`) {
		t.Errorf("stderr %q lacks the unknown help topic message", errOut)
	}
}

func TestRun_SubcommandUnknownFlag(t *testing.T) {
	code, out, errOut := run("version", "--bogus")
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out != "" {
		t.Errorf("stdout not empty: %q", out)
	}
	if !strings.Contains(errOut, "unknown flag: --bogus") {
		t.Errorf("stderr %q lacks the unknown flag message", errOut)
	}
}

func TestNewRootCommand_FreshTree(t *testing.T) {
	a, b := NewRootCommand(), NewRootCommand()
	if a == b {
		t.Fatal("NewRootCommand returned the same command twice")
	}
	av, _, err := a.Find([]string{"version"})
	if err != nil {
		t.Fatal(err)
	}
	bv, _, err := b.Find([]string{"version"})
	if err != nil {
		t.Fatal(err)
	}
	if av == bv {
		t.Fatal("the two trees share the version command")
	}
}
