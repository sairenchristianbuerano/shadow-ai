package detect

// Terminal is the person at the keyboard. It is as small as the survey needs.
type Terminal interface {
	// Interactive reports whether a person can be asked: stdin, stdout and
	// stderr are all terminals.
	Interactive() bool
}
