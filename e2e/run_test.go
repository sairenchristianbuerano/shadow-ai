package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/code"
	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/all"
	"github.com/trustabl/shadow-ai/correlate"
	"github.com/trustabl/shadow-ai/endpoint"
	"github.com/trustabl/shadow-ai/report"
	"github.com/trustabl/shadow-ai/risk"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
	"github.com/trustabl/shadow-ai/state"
)

// This file is the stand-in for the discovery run, which is not a command in
// this build yet. It does the steps of one run in order, with the packages the
// command will call:
//
//  1. sync the connected connectors (connector.Runner, both phases);
//  2. scan the machine (endpoint.Scan and endpoint.BuildReport);
//  3. scan the local repos (code.Scan and code.BuildReport);
//  4. correlate every observation into agents (correlate.Run, Record.Fill);
//  5. score each agent (risk.Assess, Result.Fill);
//  6. finish, write and print the report (report.Finish, report.Write,
//     report.Summary);
//  7. push it when asked (report.Push), and choose the exit code
//     (report.ExitCode).
//
// What no package does yet is turn an agent's observations into the facts the
// score reads. The run here judges only what this build can judge, and only
// from a source whose sources entry claims the column's role and that read the
// agent in full: privileged access and risks from the code scan and the
// Analyzer, for agents in code, and controls from this machine's managed
// settings, for the coding agents on it. Every other column is "not checked",
// and the score says so. Touches and reach are never judged here.

// runCollector is the collector name a full run reports under.
const runCollector = "discover"

// org is what one run reads and where its report goes.
type org struct {
	// now is the run's start: the report's reported_at and every clock.
	now    time.Time
	bundle *signatures.Bundle
	// jobs are the connected connectors, each pointed at its fake through
	// endpoints. A connector with no job is listed as skipped.
	jobs      []connector.Job
	endpoints map[string]string
	hosts     []string
	client    connector.ClientOptions
	// machine is the machine to scan, nil for none. person and personDomain
	// are the endpoint scan's --person and --person-domain.
	machine              *endpoint.Env
	person, personDomain string
	// deadline, when set, is the machine scan's time limit.
	deadline time.Duration
	// repos are the local repos to scan, none for no code scan. analyzer is
	// the Analyzer to run on them; empty runs the code scan with --no-analyze.
	repos    []code.RepoInput
	analyzer string
	// state is kept between runs. Nil uses a new empty state.
	state *state.State
	// out is the report folder. Empty uses a new temporary folder.
	out string
	// push is the Console address to push to, empty for no push. token is
	// the collector token.
	push, token string
}

// outcome is what one run did.
type outcome struct {
	report  *schema.Report // the report as written
	written report.Written
	summary string // the terminal summary
	results []connector.Result
	pushed  report.PushResult
	pushErr error
	exit    int
	at      time.Time // the run's clock
}

// source names the source one observation of the run came from.
type source struct {
	id    string // the sources entry id: a connector id, endpoint or code
	claim correlate.Claim
	// looked is true when the source can see an owner and read this in full.
	looked bool
}

// endpointInfo and codeInfo describe the two scans as the command line lists
// them.
func endpointInfo() connector.Info {
	return connector.Info{
		ID: "endpoint", Name: "This machine",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess, connector.RoleControl},
		Category: connector.CategoryEndpoint, Free: true, Mode: connector.ModeSnapshot,
	}
}

func codeInfo() connector.Info {
	return connector.Info{
		ID: code.ConnectorID, Name: "Code scan",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess, connector.RoleRisk},
		Category: connector.CategoryCode, Free: true, Mode: connector.ModeSnapshot,
	}
}

// catalog is every source this build knows, in id order.
func catalog() []connector.Info {
	infos := []connector.Info{codeInfo(), endpointInfo()}
	for _, c := range all.Connectors() {
		infos = append(infos, c.Info())
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].ID < infos[j].ID })
	return infos
}

// embedded returns the built-in signatures bundle.
func embedded(t testing.TB) *signatures.Bundle {
	t.Helper()
	b, err := signatures.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// bundleDay is the day the bundle's data was made.
func bundleDay(t testing.TB, b *signatures.Bundle) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", b.Version)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// runID is a run id made from the run's time, so the same run gives the same
// bytes.
func runID(at time.Time) string { return fmt.Sprintf("%032x", at.Unix()) }

// noSleep makes a push's retries wait for nothing.
func noSleep(ctx context.Context, _ time.Duration) error { return ctx.Err() }

// copyRepo copies the fixture repo out of this repo's work tree, so the code
// scan never reads this repo's history.
func copyRepo(t testing.TB) string {
	t.Helper()
	return copyTree(t, filepath.Join("testdata", "repo"))
}

// copyTree copies the folder src into a new temporary folder.
func copyTree(t testing.TB, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// discover does one run over o and fails the test when the run itself breaks.
func discover(t testing.TB, o org) outcome {
	t.Helper()
	ctx := context.Background()
	at := o.now.UTC().Truncate(time.Second)
	clock := func() time.Time { return at }
	stamp := at.Format(time.RFC3339)
	st := o.state
	if st == nil {
		st = state.New()
	}
	cat := catalog()

	var (
		observations []schema.Observation
		from         []source
		sources      []schema.SourceEntry
		notCovered   []string
		setups       []schema.Setup
	)
	lastOK := func(id string, used bool) string {
		if used {
			return stamp
		}
		if when, ok := st.LastOK(id); ok {
			return when.UTC().Format(time.RFC3339)
		}
		return ""
	}

	// 1. The connectors.
	var results []connector.Result
	if len(o.jobs) > 0 {
		client := o.client
		client.Now = clock
		runner := connector.Runner{
			Client: client, Endpoints: o.endpoints, Hosts: o.hosts,
			Signatures: o.bundle, Now: clock,
		}
		var err error
		results, err = runner.Run(ctx, o.jobs)
		if err != nil {
			t.Fatalf("connector runner: %v", err)
		}
	}
	ran := map[string]bool{}
	for _, res := range results {
		info := infoOf(cat, res.ID)
		used := res.Status == connector.StatusUsed
		sources = append(sources, report.SourceEntry(info, res, lastOK(res.ID, used)))
		ran[res.ID] = true
		if res.Output == nil {
			continue
		}
		looked := used && hasRole(info.Roles, connector.RoleIdentity)
		for _, obs := range res.Output.Observations {
			// A connector leaves the collector blank: the run names it.
			obs.Collector = runCollector
			observations = append(observations, obs)
			from = append(from, source{id: res.ID, looked: looked})
		}
	}
	for _, c := range all.Connectors() {
		if info := c.Info(); !ran[info.ID] {
			sources = append(sources, report.SkippedEntry(info, lastOK(info.ID, false)))
		}
	}

	// 2. This machine.
	var machine *endpoint.Result
	if o.machine != nil {
		res, err := endpoint.Scan(ctx, endpoint.Options{
			Bundle: o.bundle, Env: *o.machine, Person: o.person, PersonDomain: o.personDomain,
			Deadline: o.deadline, Now: clock,
		})
		switch {
		case errors.Is(err, endpoint.ErrNoReadableHome):
			sources = append(sources, report.SourceEntry(endpointInfo(), connector.Result{
				ID: "endpoint", Status: connector.StatusFailed,
				Problem: connector.Problemf(connector.CodeMissingPermission, "no home on this machine could be read"),
			}, lastOK("endpoint", false)))
		case err != nil:
			t.Fatalf("endpoint scan: %v", err)
		default:
			out, err := endpoint.BuildReport(res, endpoint.ReportOptions{
				Collector: runCollector, At: at,
				Tool:  schema.Tool{Name: code.ToolName, Version: "0.0.0-dev", Signatures: o.bundle.Version},
				Stale: o.bundle.Stale(at), Now: at,
			})
			if err != nil {
				t.Fatalf("endpoint report: %v", err)
			}
			machine = res
			entry := out.Report.Sources[0]
			entry.LastOK = lastOK("endpoint", entry.Status == connector.StatusUsed)
			sources = append(sources, entry)
			if out.Report.NotCovered != nil {
				notCovered = append(notCovered, *out.Report.NotCovered...)
			}
			for i, obs := range out.Report.Observations {
				c := out.Owners[i]
				observations = append(observations, obs)
				from = append(from, source{
					id: "endpoint", claim: correlate.Claim{Via: c.Via, Person: c.Person, Account: c.Account},
					looked: c.OwnerLooked,
				})
			}
		}
	}

	// 3. The local repos.
	agentsInCode := map[string]code.Agent{}
	if len(o.repos) > 0 {
		res, err := code.Scan(ctx, code.Options{
			Repos: o.repos, Bundle: o.bundle, NoAnalyze: o.analyzer == "", AnalyzerPath: o.analyzer, Now: at,
		})
		if err != nil {
			t.Fatalf("code scan: %v", err)
		}
		rep, err := code.BuildReport(res, code.ReportMeta{
			Collector: runCollector, ToolVersion: "0.0.0-dev", Signatures: o.bundle.Version,
			RunID: runID(at), Now: at,
		})
		if err != nil {
			t.Fatalf("code report: %v", err)
		}
		claims := map[string]code.OwnerClaim{}
		for _, rr := range res.Repos {
			for _, a := range rr.Agents {
				fp := "repo:" + rr.Name + ":" + a.Path + "#" + a.ID
				claims[fp] = a.Owner
				agentsInCode[fp] = a
			}
			if c := rr.Candidate; c != nil {
				claims["repo:"+rr.Name+":"+c.Path] = c.Owner
			}
		}
		entry := rep.Sources[0]
		entry.LastOK = lastOK(code.ConnectorID, entry.Status == connector.StatusUsed)
		sources = append(sources, entry)
		if rep.NotCovered != nil {
			notCovered = append(notCovered, *rep.NotCovered...)
		}
		setups = append(setups, rep.Setups...)
		for _, obs := range rep.Observations {
			c := claims[obs.Fingerprint]
			observations = append(observations, obs)
			from = append(from, source{
				id:     code.ConnectorID,
				claim:  correlate.Claim{Via: c.Via, Person: c.Person, Account: c.Account},
				looked: c.OwnerLooked,
			})
		}
	}

	// 4 to 6. Correlation, the score and the report.
	final, err := build(gathered{
		at: at, bundle: o.bundle, state: st, catalog: cat,
		observations: observations, from: from, sources: sources,
		notCovered: notCovered, setups: setups, machine: machine, inCode: agentsInCode,
	}, nil)
	if err != nil {
		t.Fatalf("%v", err)
	}
	dir := o.out
	if dir == "" {
		dir = filepath.Join(t.TempDir(), report.DefaultDir)
	}
	written, err := report.Write(final, report.Options{Dir: dir, Formats: report.DefaultFormats(), Schema: 2, Now: at})
	if err != nil {
		t.Fatalf("writing the report: %v", err)
	}
	var sum bytes.Buffer
	if err := report.Summary(&sum, final, written, cat); err != nil {
		t.Fatalf("summary: %v", err)
	}

	// 7. The push, the state and the exit code.
	out := outcome{report: final, written: written, summary: sum.String(), results: results, at: at}
	pushFailed := false
	if o.push != "" {
		u, err := report.PushURL(o.push)
		if err != nil {
			t.Fatalf("push address: %v", err)
		}
		tok, err := report.CheckToken(o.token)
		if err != nil {
			t.Fatalf("push token: %v", err)
		}
		out.pushed, out.pushErr = report.Push(ctx, final, report.PushOptions{URL: u, Token: tok, Now: at, Sleep: noSleep})
		pushFailed = out.pushErr != nil
	}
	for _, s := range final.Sources {
		if s.Status == connector.StatusUsed {
			if err := st.SetLastOK(s.ID, at); err != nil {
				t.Fatalf("state: %v", err)
			}
		}
	}
	out.exit = report.ExitCode(report.Outcome{NoneInFull: !report.ReadInFull(final.Sources), PushFailed: pushFailed})
	return out
}

// gathered is what the sources of one run gave: every observation with the
// source it came from, the sources entries, and what the scans add.
type gathered struct {
	at           time.Time
	bundle       *signatures.Bundle
	state        *state.State
	catalog      []connector.Info
	observations []schema.Observation
	from         []source // one per observation
	sources      []schema.SourceEntry
	notCovered   []string
	setups       []schema.Setup
	machine      *endpoint.Result      // nil when no machine was scanned
	inCode       map[string]code.Agent // agents in code by fingerprint
}

// build is steps 4 to 6 of a run: it correlates the observations into
// agents, scores each, and finishes the report. lap, when set, is called after
// each step with its name.
func build(g gathered, lap func(step string)) (*schema.Report, error) {
	if lap == nil {
		lap = func(string) {}
	}
	inputs := make([]correlate.Input, len(g.observations))
	for i, obs := range g.observations {
		inputs[i] = correlate.Input{Observation: obs, Owner: g.from[i].claim, OwnerLooked: g.from[i].looked}
	}
	found, err := correlate.Run(inputs, correlate.Options{At: g.at, Bundle: g.bundle, State: g.state})
	if err != nil {
		return nil, fmt.Errorf("correlate: %w", err)
	}
	lap("correlate")

	read := readRoles(g.sources)
	agents := make([]schema.Agent, 0, len(found.Agents))
	for _, rec := range found.Agents {
		var a schema.Agent
		rec.Fill(&a)
		f, notChecked := factsOf(rec, g.observations, g.from, read, g.machine, g.inCode)
		risk.Assess(f, g.at).Fill(&a)
		// The score fills its own columns; the risks column is the run's.
		a.Risks = slices.Clone(f.Risks)
		a.NotChecked = sortedSet(append(a.NotChecked, notChecked...))
		agents = append(agents, a)
	}
	lap("score")

	stamp := g.at.Format(time.RFC3339)
	r := &schema.Report{
		SchemaVersion: schema.Version2,
		Collector:     runCollector,
		ReportedAt:    stamp,
		Observations:  g.observations,
		Tool:          &schema.Tool{Name: code.ToolName, Version: "0.0.0-dev", Signatures: g.bundle.Version},
		Run:           &schema.Run{ID: runID(g.at), Part: 1, Parts: 1},
		Sources:       g.sources,
		Agents:        agents,
		Setups:        g.setups,
	}
	if nc := sortedSet(append(slices.Clone(g.notCovered), found.NotCovered...)); len(nc) > 0 {
		if len(nc) > 64 {
			nc = nc[:64]
		}
		r.NotCovered = &nc
	}
	final := report.Finish(r, g.catalog)
	lap("finish")
	return final, nil
}

// infoOf finds a source in the catalog.
func infoOf(cat []connector.Info, id string) connector.Info {
	for _, info := range cat {
		if info.ID == id {
			return info
		}
	}
	return connector.Info{ID: id}
}

func hasRole(roles []connector.Role, want connector.Role) bool {
	return slices.Contains(roles, want)
}

// readRoles maps each source read in full to the roles its sources entry
// claims.
func readRoles(sources []schema.SourceEntry) map[string][]string {
	read := map[string][]string{}
	for _, s := range sources {
		if s.Status == connector.StatusUsed {
			read[s.ID] = s.Roles
		}
	}
	return read
}

// factsOf works out the facts the score reads for one agent, and the columns
// no source could check. A column is checked when a source that claims its
// role read one of the agent's observations in full.
func factsOf(rec correlate.Record, observations []schema.Observation, from []source,
	read map[string][]string, machine *endpoint.Result, inCode map[string]code.Agent) (risk.Facts, []string) {
	roles := map[string]bool{}
	var codeAgents []code.Agent
	var fromMachine bool
	for _, m := range rec.Members {
		for _, role := range read[from[m].id] {
			roles[role] = true
		}
		if a, ok := inCode[observations[m].Fingerprint]; ok {
			codeAgents = append(codeAgents, a)
		}
		if from[m].id == "endpoint" {
			fromMachine = true
		}
	}

	f := risk.Facts{
		Owner:             ownerTier(rec.Owner),
		FirstSeen:         rec.FirstSeen,
		Confidence:        rec.Confidence,
		AgentType:         rec.AgentType,
		OnPersonsMachine:  rec.AgentType == "coding_agent" && len(rec.Devices) > 0,
		RuntimeKnown:      len(rec.Devices) > 0 || rec.Layer == 3,
		Repo:              rec.Repo,
		FrameworkDetected: len(codeAgents) > 0,
	}
	// This stand-in builds no touches, so the column is never claimed.
	notChecked := []string{"touches"}

	// Access. Only the code scan judges it here: an agent in code is
	// privileged when one of its tools is, unless the Analyzer could not see
	// its tools. Nothing in this build judges reach, so it stays not checked.
	if roles[schema.RoleAccess] && len(codeAgents) > 0 {
		f.Privileged = risk.NoneFound
		for _, a := range codeAgents {
			switch {
			case a.Privileged:
				f.Privileged = risk.Found
			case a.Opaque && f.Privileged == risk.NoneFound:
				f.Privileged = risk.NotChecked
			}
		}
	}

	// Risks: in this build only the Analyzer's findings can be checked.
	if roles[schema.RoleRisk] && len(codeAgents) > 0 {
		f.SignalsChecked = []string{risk.SignalFinding}
		for _, a := range codeAgents {
			if sev := worst(a.Findings); sev != "" {
				f.Risks = append(f.Risks, schema.Risk{Signal: risk.SignalFinding, Severity: sev, Sources: 1})
			}
		}
	} else {
		notChecked = append(notChecked, "risks")
	}

	// Controls. Only this machine's managed settings are read, for the
	// coding agents on it. No connector reads controls in this build, so any
	// other agent's controls, and so its stage, are not checked.
	if fromMachine && machine != nil && f.OnPersonsMachine {
		f.Controls.Managed = &risk.Managed{AllRead: managedRead(machine, rec.Keys)}
		for _, c := range machine.Controls {
			if slices.Contains(rec.Keys, c.Target) {
				f.Controls.Enforced = append(f.Controls.Enforced, schema.Control{Mechanism: c.Mechanism, Strength: c.Strength})
			}
		}
	}
	return f, notChecked
}

// managedRead reports whether every local managed source of the clients an
// agent's keys name was read. An agent no setup speaks for was not read.
func managedRead(machine *endpoint.Result, keys []string) bool {
	seen := false
	for _, s := range machine.Setups {
		if !slices.Contains(keys, "process-name:"+s.Client) {
			continue
		}
		seen = true
		if !s.ManagedRead {
			return false
		}
	}
	return seen
}

// ownerTier is how sure the run is about an owner.
func ownerTier(o *schema.Owner) risk.OwnerTier {
	switch {
	case o == nil:
		return risk.OwnerNone
	case o.Strength == "weak":
		return risk.OwnerWeak
	}
	return risk.OwnerStrong
}

// worst is the highest severity a finding count holds, or "".
func worst(f schema.Findings) string {
	switch {
	case f.Critical > 0:
		return risk.SeverityCritical
	case f.High > 0:
		return risk.SeverityHigh
	case f.Medium > 0:
		return risk.SeverityMedium
	case f.Low > 0:
		return risk.SeverityLow
	}
	return ""
}

// sortedSet is list in order with its repeats gone, or nil when empty.
func sortedSet(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

// machineAt is the macOS machine of the endpoint package's fixture, under the
// host name the operating system reports: with capitals, as macOS gives it.
func machineAt(t testing.TB, hostname string) *endpoint.Env {
	t.Helper()
	dir := filepath.Join("..", "endpoint", "testdata", "darwin")
	data, err := os.ReadFile(filepath.Join(dir, "processes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var procs []endpoint.Process
	if err := json.Unmarshal(data, &procs); err != nil {
		t.Fatal(err)
	}
	return &endpoint.Env{
		OS: "darwin", Root: filepath.Join(dir, "root"), Elevated: true, Hostname: hostname,
		Current:   endpoint.Home{Account: "dana", Path: "/Users/dana", Person: true},
		Processes: func() ([]endpoint.Process, error) { return procs, nil },
	}
}
