package endpoint

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trustabl/shadow-ai/endpoint/internal/safefs"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// Options is what one machine scan needs.
type Options struct {
	Bundle       *signatures.Bundle
	Env          Env
	Machine      string           // --machine; "" uses Env.Hostname
	Person       string           // --person
	PersonDomain string           // --person-domain
	Limits       safefs.Limits    // zero: safefs.DefaultLimits()
	Deadline     time.Duration    // zero: 5 * time.Minute
	Now          func() time.Time // nil: time.Now
}

// Result is everything one scan read, before it becomes a report.
type Result struct {
	Machine        Machine
	Homes          []Home // read, each with its Owner claim
	Person         string // --person, as given
	PersonAccounts int
	OtherAccounts  int
	Findings       []Finding
	Parts          []Part
	Controls       []Control
	MCP            []MCPUse
	Setups         []Setup
	Gaps           map[string]int
	Complete       bool // read in full: no deadline, no denied read, no cap hit
}

// ErrNoReadableHome is returned when no home on the machine could be read.
var ErrNoReadableHome = errors.New("no home on this machine could be read")

const defaultScanDeadline = 5 * time.Minute

// Scan runs every reader over one machine.
func Scan(ctx context.Context, o Options) (*Result, error) {
	if o.Bundle == nil {
		return nil, errors.New("endpoint: no signatures bundle")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	span := o.Deadline
	if span <= 0 {
		span = defaultScanDeadline
	}
	deadline := now().Add(span)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	name, err := DeviceName(firstNonEmpty(o.Machine, o.Env.Hostname))
	if err != nil {
		return nil, fmt.Errorf("endpoint: machine name: %w", err)
	}

	// Listing the homes is a few directory reads and the least a report
	// needs, so it runs outside the deadline; everything read inside the
	// homes runs under it. A scan that runs out of time still reports.
	listFS := safefs.New(o.Env.Root, o.Limits, time.Time{}, o.Now)
	listed, persons, others := listHomes(o.Env, listFS)
	fs := safefs.New(o.Env.Root, o.Limits, deadline, o.Now)
	for code, n := range listFS.Gaps() {
		fs.Count(code, n)
	}
	s := &scanner{env: o.Env, fs: fs, bundle: o.Bundle}

	s.homes = readableHomes(fs, listed)
	if len(s.homes) == 0 {
		return nil, ErrNoReadableHome
	}
	res := &Result{Person: o.Person, PersonAccounts: persons, OtherAccounts: others}

	fs.Account("", "")
	res.Machine, err = readMachine(s, name)
	if err != nil {
		return nil, fmt.Errorf("endpoint: %w", err)
	}

	cancelled := false
	step := func(run func()) {
		if cancelled || ctx.Err() != nil {
			cancelled = true
			return
		}
		run()
	}
	step(func() { res.Findings = append(res.Findings, s.apps()...) })
	step(func() { res.Findings = append(res.Findings, s.packages()...) })
	step(func() { res.Findings = append(res.Findings, s.extensions()...) })
	step(func() { res.Findings = append(res.Findings, s.configs()...) })
	step(func() { res.Findings = append(res.Findings, s.processes()...) })
	step(func() {
		uses, finds := s.mcpConfigs()
		res.MCP = append(res.MCP, uses...)
		res.Findings = append(res.Findings, finds...)
	})
	step(func() {
		var uses []MCPUse
		res.Parts, res.Controls, res.Setups, uses = s.agentParts()
		res.MCP = append(res.MCP, uses...)
	})
	step(func() { s.claimOwners(o, persons) })
	if cancelled && fs.Gaps()[schema.GapScanDeadline] == 0 {
		fs.Count(schema.GapScanDeadline, 1)
	}

	res.Homes = s.homes
	res.Gaps = fs.Gaps()
	if others > 0 {
		res.Gaps[GapOtherAccounts] = others
	}
	res.Complete = readInFull(res.Gaps)
	return res, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// readableHomes keeps the homes that exist and can be listed. A home that
// is a link is kept (the OS creates it); one that is gone or denied is not.
func readableHomes(fs *safefs.Reader, homes []Home) []Home {
	var out []Home
	for _, h := range homes {
		fs.Account("", "")
		e, err := fs.Stat(h.Path)
		switch {
		case err == nil:
			if !e.Dir && !e.Link {
				continue
			}
		case errors.Is(err, safefs.ErrNotExist), errors.Is(err, safefs.ErrDenied):
			continue
		}
		out = append(out, h)
	}
	return out
}

// claimOwners fills each person home's owner claim (Call 7).
func (s *scanner) claimOwners(o Options, persons int) {
	byDomain := o.PersonDomain != "" && !(persons <= 1 && o.Person != "")
	for i := range s.homes {
		h := &s.homes[i]
		if !h.Person {
			continue
		}
		s.fs.Account(h.Account, h.Path)
		addr, looked := readOwnerAddress(s, *h)
		claim := OwnerClaim{Via: "home_account", Account: h.Account, Person: addr, OwnerLooked: looked}
		if byDomain {
			p := strings.ToLower(h.Account) + "@" + strings.ToLower(o.PersonDomain)
			if schema.ValidPerson(p) {
				claim.Via, claim.Person = "person_domain", p
			}
		}
		h.Owner = claim
	}
	s.fs.Account("", "")
}

// readInFull applies Call 6: no deadline, no denied read, no cap hit.
func readInFull(gaps map[string]int) bool {
	for code, n := range gaps {
		if n <= 0 {
			continue
		}
		if code == schema.GapScanDeadline || code == schema.GapSkippedCap || strings.HasPrefix(code, "read_denied.") {
			return false
		}
	}
	return true
}
