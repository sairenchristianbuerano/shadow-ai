package detect

import (
	"io"
	"strings"
	"testing"
)

func TestReadLine(t *testing.T) {
	r := strings.NewReader("first\r\nsecond\nthird")
	for _, want := range []string{"first", "second", "third"} {
		got, err := readLine(r)
		if err != nil || got != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	if _, err := readLine(r); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestReadLine_ReadsNothingPastTheLine(t *testing.T) {
	r := strings.NewReader("a\nrest")
	if _, err := readLine(r); err != nil {
		t.Fatal(err)
	}
	if r.Len() != len("rest") {
		t.Fatalf("%d bytes left", r.Len())
	}
}

func TestReadLine_TooLongIsAnErrorThatHoldsNothing(t *testing.T) {
	secret := strings.Repeat("k", maxAnswer+10)
	_, err := readLine(strings.NewReader(secret + "\nnext\n"))
	if err == nil || strings.Contains(err.Error(), "kkk") {
		t.Fatalf("err = %v", err)
	}
	ok, err := readLine(strings.NewReader(strings.Repeat("k", maxAnswer) + "\n"))
	if err != nil || len(ok) != maxAnswer {
		t.Fatalf("a line of exactly 4 KiB must be read: %v", err)
	}
}
