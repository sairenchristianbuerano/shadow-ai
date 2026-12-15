package cli

// Exit codes the endpoint command adds to ExitOK and ExitError.
const (
	// ExitNoMachine means no home on the machine could be read.
	ExitNoMachine = 3
	// ExitPartial means a report was printed but some of the machine was not
	// read in full.
	ExitPartial = 5
)

// exitError carries an exit code out of a command. A message that is empty
// prints nothing.
type exitError struct {
	code int
	msg  string
}

func (e *exitError) Error() string { return e.msg }
