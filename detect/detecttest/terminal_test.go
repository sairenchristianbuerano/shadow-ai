package detecttest_test

import (
	"io"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/detect/detecttest"
)

// recorder is a testing.TB that records failures instead of failing.
type recorder struct {
	testing.TB
	errs     []string
	cleanups []func()
}

func (r *recorder) Helper()                   {}
func (r *recorder) Errorf(f string, a ...any) { r.errs = append(r.errs, f) }
func (r *recorder) Cleanup(fn func())         { r.cleanups = append(r.cleanups, fn) }
func (r *recorder) finish() {
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
}

func TestTerminal_Transcript(t *testing.T) {
	rec := &recorder{}
	term := detecttest.NewTerminal(rec).Secret("s3cret").Line("acme").EOF()
	term.Say("hello")
	if _, err := term.AskSecret("  token (hidden): "); err != nil {
		t.Fatal(err)
	}
	if v, _ := term.Ask("  domain: "); v != "acme" {
		t.Fatalf("answer %q", v)
	}
	if _, err := term.Ask("  more: "); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
	rec.finish()
	want := "hello\n  token (hidden): [hidden]\n  domain: acme\n  more: \n"
	if got := term.Transcript(); got != want {
		t.Fatalf("transcript %q", got)
	}
	if strings.Contains(term.Transcript(), "s3cret") || len(rec.errs) != 0 {
		t.Fatalf("unexpected: %v", rec.errs)
	}
}

func TestTerminal_FailsOnWrongKindPastScriptAndUnread(t *testing.T) {
	rec := &recorder{}
	term := detecttest.NewTerminal(rec).Line("visible")
	if _, err := term.AskSecret("  token (hidden): "); err == nil {
		t.Fatal("a hidden read of a visible answer must fail")
	}
	if _, err := term.Ask("  b: "); err == nil {
		t.Fatal("a read past the script must fail")
	}
	rec.finish()
	if len(rec.errs) != 2 {
		t.Fatalf("want 2 failures, got %v", rec.errs)
	}

	rec2 := &recorder{}
	detecttest.NewTerminal(rec2).Line("never read")
	rec2.finish()
	if len(rec2.errs) != 1 {
		t.Fatalf("unread answers must fail: %v", rec2.errs)
	}
}
