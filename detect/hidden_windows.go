//go:build windows

package detect

import (
	"os"
	"os/signal"

	"golang.org/x/term"
)

// exitCtrlC is the code a Windows program ends with after Ctrl-C.
const exitCtrlC = 0xC000013A

// readHidden reads without echo. If Ctrl-C comes during the read, it puts the
// console mode back as it was, so echo does not stay off, then ends the
// process with the code Ctrl-C gives. It stops listening on every return.
func readHidden(fd int) ([]byte, error) {
	state, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	ch := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(ch, os.Interrupt)
	defer func() {
		signal.Stop(ch)
		close(done)
	}()
	go func() {
		select {
		case <-ch:
			_ = term.Restore(fd, state)
			code := uint32(exitCtrlC) // a variable: on 32-bit Windows int(code) wraps, and the code stays 0xC000013A
			os.Exit(int(code))
		case <-done:
		}
	}()
	return term.ReadPassword(fd)
}
