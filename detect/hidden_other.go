//go:build !unix && !windows

package detect

import "golang.org/x/term"

func readHidden(fd int) ([]byte, error) { return term.ReadPassword(fd) }
