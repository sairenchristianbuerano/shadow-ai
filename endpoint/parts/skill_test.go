package parts

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const planted = "planted-value-never-printed"

func TestReadSkill_AnalyzerFixture(t *testing.T) {
	src := "---\nname: deploy\ndescription: Deploy the app\nallowed-tools: Bash(git *), Read\n---\n# Body\nRun it.\n"
	s, err := ReadSkill([]byte(src), "fb", nil)
	if err != nil || s.Name != "deploy" || !reflect.DeepEqual(s.Tools, []string{"Bash", "Read"}) || s.ShellAny {
		t.Fatalf("%+v %v", s, err)
	}
	s, _ = ReadSkill([]byte("---\nname: x\nallowed-tools: [Bash]\n---\n"), "fb", nil)
	if !s.ShellAny {
		t.Fatalf("list form: %+v", s)
	}
	s, err = ReadSkill([]byte("# just text\n"), "fb", nil)
	if err != nil || s.Name != "fb" {
		t.Fatalf("no frontmatter: %+v %v", s, err)
	}
	want := Hook{Event: "PreToolUse", Handler: "command", Program: "other"}
	grouped := "---\nname: g\nhooks:\n  PreToolUse:\n    - matcher: Bash\n      hooks:\n        - type: command\n          command: ./check.sh\n---\n"
	flat := "---\nname: f\nhooks:\n  PreToolUse:\n    - type: command\n      command: ./check.sh\n---\n"
	for name, src := range map[string]string{"grouped": grouped, "flat": flat} {
		s, err := ReadSkill([]byte(src), "fb", nil)
		if err != nil || len(s.Hooks) != 1 {
			t.Fatalf("%s: %+v %v", name, s, err)
		}
		got := s.Hooks[0]
		if name == "grouped" {
			if got.Matcher != "Bash" {
				t.Fatalf("matcher %q", got.Matcher)
			}
			got.Matcher = ""
		}
		if got != want {
			t.Fatalf("%s: %+v", name, got)
		}
	}
}

func TestReadSkill_ColonFallback(t *testing.T) {
	src := "---\nname: odd\ndescription: Use when: x\nallowed-tools: Bash\n---\nbody\n"
	s, err := ReadSkill([]byte(src), "fb", nil)
	if err != nil || s.Name != "odd" || !s.ShellAny {
		t.Fatalf("%+v %v", s, err)
	}
	listed := "---\ndescription: a: b\nallowed-tools:\n  - Read\n  - \"Grep\"\n---\n"
	s, err = ReadSkill([]byte(listed), "fb", nil)
	if err != nil || !reflect.DeepEqual(s.Tools, []string{"Grep", "Read"}) || s.Name != "fb" {
		t.Fatalf("%+v %v", s, err)
	}
	hooked := "---\ndescription: a: b\nname: h\nhooks:\n  PreToolUse:\n    - type: command\n      command: x\n---\n"
	if s, _ = ReadSkill([]byte(hooked), "fb", nil); len(s.Hooks) != 0 || s.Name != "h" {
		t.Fatalf("hooks must not be read from a refused block: %+v", s)
	}
	none := "---\ndescription: a: b\n---\n"
	s, err = ReadSkill([]byte(none), "fb", nil)
	if err == nil || s.Name != "fb" {
		t.Fatalf("want error and fallback name: %+v %v", s, err)
	}
}

func TestReadSkill_NeverKeepsText(t *testing.T) {
	src := "---\nname: s\n---\nbody " + planted + "\n"
	s, _ := ReadSkill([]byte(src), "fb", nil)
	if strings.Contains(fmt.Sprintf("%+v", s), planted) {
		t.Fatal("body leaked")
	}
}

func TestReadSubagent(t *testing.T) {
	src := "---\nname: reviewer\ntools: Read, Grep\nmodel: sonnet\n---\nbody " + planted + "\n"
	a, err := ReadSubagent([]byte(src), "fb")
	if err != nil || a.Name != "reviewer" || a.Model != "sonnet" || !reflect.DeepEqual(a.Tools, []string{"Grep", "Read"}) {
		t.Fatalf("%+v %v", a, err)
	}
	if strings.Contains(fmt.Sprintf("%+v", a), planted) {
		t.Fatal("leak")
	}
	a, err = ReadSubagent([]byte("---\ndescription: Use when: x\ntools: Read\nmodel: haiku\n---\n"), "fb")
	if err != nil || a.Model != "haiku" || a.Name != "fb" || len(a.Tools) != 1 {
		t.Fatalf("fallback: %+v %v", a, err)
	}
}

func FuzzReadSkill(f *testing.F) {
	f.Add([]byte("---\nname: a\nallowed-tools: Bash\n---\nbody"))
	f.Add([]byte("---\ndescription: a: b\ntools:\n  - x\n---\n"))
	f.Add([]byte("---\nhooks:\n  E:\n    - hooks: [{type: command, command: c}]\n---\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, _ := ReadSkill(data, "fb", nil)
		if s.Name == "" {
			t.Fatal("empty name")
		}
		_, _ = ReadSubagent(data, "fb")
	})
}
