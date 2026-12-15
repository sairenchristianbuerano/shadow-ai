package detect

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

const (
	maxAnswer  = 4 << 10
	maxDiscard = 1 << 20
	errTooLong = "detect: the answer is too long"
)

type osTerminal struct{ w io.Writer }

// OSTerminal is the real terminal. Prompts and lines go to w, which should be
// stderr, and answers come from stdin.
func OSTerminal(w io.Writer) Terminal { return &osTerminal{w: w} }

func (t *osTerminal) Interactive() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if !term.IsTerminal(int(f.Fd())) {
			return false
		}
	}
	return true
}

func (t *osTerminal) Say(line string) { fmt.Fprintln(t.w, line) }

func (t *osTerminal) Ask(prompt string) (string, error) {
	fmt.Fprint(t.w, prompt)
	return readLine(os.Stdin)
}

func (t *osTerminal) AskSecret(prompt string) (string, error) {
	fmt.Fprint(t.w, prompt)
	b, err := readHidden(int(os.Stdin.Fd()))
	fmt.Fprintln(t.w)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return "", io.EOF
		}
		return "", errors.New("detect: could not read the answer")
	}
	return string(b), nil
}

// readLine reads one byte at a time, so nothing past the line is taken from
// the input and a later read gets its own. It stops at a newline, drops a
// trailing carriage return, and refuses a line over 4 KiB without keeping it.
func readLine(r io.Reader) (string, error) {
	var line []byte
	one := make([]byte, 1)
	tooLong := false
	for n := 0; ; {
		c, err := r.Read(one)
		if c == 1 {
			n++
			if one[0] == '\n' {
				break
			}
			if !tooLong {
				if len(line) >= maxAnswer {
					tooLong, line = true, nil
				} else {
					line = append(line, one[0])
				}
			} else if n > maxAnswer+maxDiscard {
				break
			}
			continue
		}
		if err != nil {
			if errors.Is(err, io.EOF) && (n > 0) {
				break
			}
			if errors.Is(err, io.EOF) {
				return "", io.EOF
			}
			return "", errors.New("detect: could not read the answer")
		}
	}
	if tooLong {
		return "", errors.New(errTooLong)
	}
	if k := len(line); k > 0 && line[k-1] == '\r' {
		line = line[:k-1]
	}
	return string(line), nil
}
