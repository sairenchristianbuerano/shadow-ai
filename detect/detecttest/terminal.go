package detecttest

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

type answer struct {
	text   string
	hidden bool
	eof    bool
}

// Terminal is a scripted person. Questions take the scripted answers in
// order. A hidden question must meet a Secret answer and a visible one a Line
// answer, or the test fails.
type Terminal struct {
	// Off makes Interactive report false.
	Off bool

	t      testing.TB
	mu     sync.Mutex
	script []answer
	pos    int
	lines  []string
}

// NewTerminal returns a Terminal that fails t on a wrong question, on a
// question past the script, and, when the test ends, on answers never read.
func NewTerminal(t testing.TB) *Terminal {
	t.Helper()
	term := &Terminal{t: t}
	t.Cleanup(func() {
		term.mu.Lock()
		defer term.mu.Unlock()
		if n := len(term.script) - term.pos; n > 0 {
			t.Errorf("detecttest: %d scripted answers were never read", n)
		}
	})
	return term
}

// Line scripts a visible answer.
func (t *Terminal) Line(text string) *Terminal { return t.add(answer{text: text}) }

// Secret scripts a hidden answer.
func (t *Terminal) Secret(text string) *Terminal { return t.add(answer{text: text, hidden: true}) }

// EOF scripts the end of input, for a hidden or a visible question.
func (t *Terminal) EOF() *Terminal { return t.add(answer{eof: true}) }

func (t *Terminal) add(a answer) *Terminal {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.script = append(t.script, a)
	return t
}

// Transcript is every line shown and every question with its answer, one per
// line. Hidden answers show as [hidden].
func (t *Terminal) Transcript() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.lines) == 0 {
		return ""
	}
	return strings.Join(t.lines, "\n") + "\n"
}

// Interactive is true unless Off is set.
func (t *Terminal) Interactive() bool { return !t.Off }

// Say records a line.
func (t *Terminal) Say(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines = append(t.lines, line)
}

// Ask takes the next answer, which must be a visible one.
func (t *Terminal) Ask(prompt string) (string, error) { return t.read(prompt, false) }

// AskSecret takes the next answer, which must be a hidden one.
func (t *Terminal) AskSecret(prompt string) (string, error) { return t.read(prompt, true) }

func (t *Terminal) read(prompt string, hidden bool) (string, error) {
	t.t.Helper()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pos >= len(t.script) {
		t.lines = append(t.lines, prompt)
		t.t.Errorf("detecttest: a question was asked after the script ended: %q", prompt)
		return "", errors.New("detecttest: no scripted answer")
	}
	a := t.script[t.pos]
	t.pos++
	if a.eof {
		t.lines = append(t.lines, prompt)
		return "", io.EOF
	}
	if a.hidden != hidden {
		kind := map[bool]string{true: "hidden", false: "visible"}
		t.lines = append(t.lines, prompt)
		t.t.Errorf("detecttest: answer %d was scripted as %s but the question %q is %s",
			t.pos, kind[a.hidden], prompt, kind[hidden])
		return "", errors.New("detecttest: the answer does not fit the question")
	}
	if hidden {
		t.lines = append(t.lines, prompt+"[hidden]")
	} else {
		t.lines = append(t.lines, prompt+a.text)
	}
	return a.text, nil
}
