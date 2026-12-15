package connectortest

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/trustabl/shadow-ai/connector"
)

// Now is the time every helper here reports, so a test never depends on the
// clock.
var Now = time.Date(2026, time.January, 15, 9, 30, 0, 0, time.UTC)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// Options are client options for tests: plain HTTP is allowed, nothing waits
// between tries (unless the context has ended) and the time is the fixed Now.
// Give them to a Runner so its passes behave the same way.
func Options() connector.ClientOptions {
	return connector.ClientOptions{
		AllowPlainHTTP: true,
		Sleep:          func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
		Now:            func() time.Time { return Now },
	}
}

// Client is a client built from Options.
func Client() *connector.Client { return connector.NewClient(Options()) }

// Input is an input for one pass: the settings and credential given, the
// fixed Now, a test client, an empty view and a log that discards.
func Input(settings, credential map[string]string) connector.Input {
	return connector.Input{
		Settings:   settings,
		Credential: credential,
		Now:        Now,
		Client:     Client(),
		Run:        View{},
		Log:        discardLog(),
	}
}

// Fake is a connector whose behavior a test sets. It records every input it
// is synced with.
type Fake struct {
	Meta       connector.Info
	DetectFunc func(context.Context, connector.Env) (connector.Availability, error)
	SyncFunc   func(context.Context, connector.Input) (*connector.Output, error)

	mu     sync.Mutex
	inputs []connector.Input
}

// NewFake is a fake with a valid Info: the name is the id, the role is found,
// the category is saas, the mode is snapshot and it has never been tested.
func NewFake(id string) *Fake {
	return &Fake{Meta: connector.Info{
		ID:       id,
		Name:     id,
		Roles:    []connector.Role{connector.RoleFound},
		Category: connector.CategorySaaS,
		Mode:     connector.ModeSnapshot,
	}}
}

// Info describes the fake.
func (f *Fake) Info() connector.Info { return f.Meta }

// Detect calls DetectFunc. With none set it finds nothing.
func (f *Fake) Detect(ctx context.Context, env connector.Env) (connector.Availability, error) {
	if f.DetectFunc == nil {
		return connector.Availability{}, nil
	}
	return f.DetectFunc(ctx, env)
}

// Sync records its input, then calls SyncFunc. With none set it returns an
// output that read one record. The recorded input has its own copy of the
// maps, so it still holds a credential after a runner clears the job's.
func (f *Fake) Sync(ctx context.Context, in connector.Input) (*connector.Output, error) {
	kept := in
	kept.Settings = maps.Clone(in.Settings)
	kept.Credential = maps.Clone(in.Credential)
	kept.Endpoints = maps.Clone(in.Endpoints)
	f.mu.Lock()
	f.inputs = append(f.inputs, kept)
	f.mu.Unlock()
	if f.SyncFunc == nil {
		return &connector.Output{Read: 1}, nil
	}
	return f.SyncFunc(ctx, in)
}

// Inputs lists the input of every Sync so far, in order, with copies of the
// maps.
func (f *Fake) Inputs() []connector.Input {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]connector.Input, len(f.inputs))
	for i, in := range f.inputs {
		in.Settings = maps.Clone(in.Settings)
		in.Credential = maps.Clone(in.Credential)
		in.Endpoints = maps.Clone(in.Endpoints)
		out[i] = in
	}
	return out
}

// View is a RunView a test fills in. Its methods return copies.
type View struct {
	Repos, Hosts []string
	Platforms    map[string][]string
	// SyncedIDs holds the connectors that count as synced.
	SyncedIDs map[string]bool
}

// ReposWithAgents lists the repositories.
func (v View) ReposWithAgents() []string { return append([]string(nil), v.Repos...) }

// HostsSeen lists the hosts.
func (v View) HostsSeen() []string { return append([]string(nil), v.Hosts...) }

// PlatformIDs lists the ids found on one platform.
func (v View) PlatformIDs(platform string) []string {
	return append([]string(nil), v.Platforms[platform]...)
}

// Synced reports whether the connector is in SyncedIDs.
func (v View) Synced(id string) bool { return v.SyncedIDs[id] }

// FakeEnv is a machine described in data.
type FakeEnv struct {
	GOOS, Home string
	// Vars are environment variables.
	Vars map[string]string
	// Path maps a program name to where it is found.
	Path map[string]string
	// Files maps a path to the file's content.
	Files map[string][]byte
	// Output maps a command line, its words joined with spaces, to what it
	// prints.
	Output map[string][]byte
}

// Env turns the description into an Env. A file or program that is not
// listed is missing, and a command with no output listed fails.
func (f FakeEnv) Env() connector.Env {
	return connector.Env{
		GOOS: f.GOOS,
		Home: f.Home,
		Vars: func(key string) (string, bool) {
			v, ok := f.Vars[key]
			return v, ok
		},
		Path: func(file string) (string, error) {
			if p, ok := f.Path[file]; ok {
				return p, nil
			}
			return "", fs.ErrNotExist
		},
		Files: func(path string) ([]byte, error) {
			if b, ok := f.Files[path]; ok {
				return append([]byte(nil), b...), nil
			}
			return nil, fs.ErrNotExist
		},
		Commands: func(_ context.Context, name string, args ...string) ([]byte, error) {
			line := strings.Join(append([]string{name}, args...), " ")
			if b, ok := f.Output[line]; ok {
				return append([]byte(nil), b...), nil
			}
			return nil, errors.New("no output is set for this command")
		},
		Client: Client(),
		Log:    discardLog(),
	}
}
