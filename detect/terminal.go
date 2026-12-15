package detect

// Terminal is the person at the keyboard.
type Terminal interface {
	// Interactive reports whether a person can be asked: stdin, stdout and
	// stderr are all terminals.
	Interactive() bool
	// Say shows one line.
	Say(line string)
	// Ask shows the prompt and reads one line. End of input is io.EOF.
	Ask(prompt string) (string, error)
	// AskSecret is Ask with nothing echoed.
	AskSecret(prompt string) (string, error)
}
