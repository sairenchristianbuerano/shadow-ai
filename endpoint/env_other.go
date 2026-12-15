//go:build !linux && !darwin && !windows

package endpoint

import (
	"errors"
	"os"
)

// LocalEnv describes this machine. This OS has no process reader.
func LocalEnv() (Env, error) {
	e, err := baseEnv()
	if err != nil {
		return Env{}, err
	}
	e.Elevated = os.Geteuid() == 0
	e.Processes = func() ([]Process, error) {
		return nil, errors.New("process list is not supported on this OS")
	}
	return e, nil
}
