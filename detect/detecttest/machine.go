package detecttest

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/trustabl/shadow-ai/detect"
)

// Machine is a machine described in data.
type Machine struct {
	GOOS, Home string
	// Vars are environment variables.
	Vars map[string]string
	// Path maps a program name to where it is found.
	Path map[string]string
	// Files maps a path to the file's content. A key also counts for Exists.
	Files map[string][]byte
	// Output maps a command line, its words joined with spaces, to what it
	// prints.
	Output map[string][]byte
	// Apps are the installed application names.
	Apps []string
	// Processes are the running process names.
	Processes []string
	// Elevated sets Machine.Elevated.
	Elevated bool
}

// Machine turns the description into a detect.Machine. A file or program that
// is not listed is missing, and a command with no output listed fails.
func (m Machine) Machine() detect.Machine {
	return detect.Machine{
		GOOS:     m.GOOS,
		Home:     m.Home,
		Elevated: m.Elevated,
		Getenv: func(key string) (string, bool) {
			v, ok := m.Vars[key]
			return v, ok
		},
		LookPath: func(file string) (string, error) {
			if p, ok := m.Path[file]; ok {
				return p, nil
			}
			return "", fs.ErrNotExist
		},
		Exists: func(path string) bool {
			_, ok := m.Files[path]
			return ok
		},
		ReadFile: func(path string) ([]byte, error) {
			if b, ok := m.Files[path]; ok {
				return append([]byte(nil), b...), nil
			}
			return nil, fs.ErrNotExist
		},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			line := strings.Join(append([]string{name}, args...), " ")
			if b, ok := m.Output[line]; ok {
				return append([]byte(nil), b...), nil
			}
			return nil, errors.New("no output is set for this command")
		},
		Apps:      func() ([]string, error) { return append([]string(nil), m.Apps...), nil },
		Processes: func() ([]string, error) { return append([]string(nil), m.Processes...), nil },
	}
}
