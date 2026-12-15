//go:build unix

package detect

import (
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

// readHidden reads without echo. If an interrupt or terminate signal comes
// during the read, it puts the terminal back as it was, stops listening and
// sends the signal again, so the default action ends the process.
func readHidden(fd int) ([]byte, error) {
	state, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	ch := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	defer func() {
		signal.Stop(ch)
		close(done)
	}()
	go func() {
		select {
		case sig := <-ch:
			_ = term.Restore(fd, state)
			signal.Stop(ch)
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(os.Getpid(), s)
			}
		case <-done:
		}
	}()
	return term.ReadPassword(fd)
}
