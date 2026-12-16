package run

import (
	"fmt"
	"slices"
	"time"

	"github.com/trustabl/shadow-ai/code"
	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/correlate"
	"github.com/trustabl/shadow-ai/endpoint"
	"github.com/trustabl/shadow-ai/report"
	"github.com/trustabl/shadow-ai/risk"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
	"github.com/trustabl/shadow-ai/state"
)

// What no package does yet is turn an agent's observations into the facts the
// score reads. The run judges only what this build can judge, and only from a
// source whose sources entry claims the column's role and that read the agent
// in full: privileged access and risks from the code scan and the Analyzer,
// for agents in code, and controls from this machine's managed settings, for
// the coding agents on it. Every other column is "not checked", and the score
// says so. Touches and reach are never judged here.

// Source is where one observation came from.
type Source struct {
	ID     string // a connector id, "endpoint" or "code"
	Claim  correlate.Claim
	Looked bool // the source can see an owner and read this in full
}

// Gathered is what the sources of one run gave: every observation with the
// source it came from, the sources entries, and what the scans add.
type Gathered struct {
	At                            time.Time
	RunID, Collector, ToolVersion string
	Bundle                        *signatures.Bundle
	State                         *state.State
	Catalog                       []connector.Info
	Observations                  []schema.Observation
	From                          []Source // one per observation
	Sources                       []schema.SourceEntry
	NotCovered                    []string
	Setups                        []schema.Setup
	Machine                       *endpoint.Result      // nil when no machine was scanned
	InCode                        map[string]code.Agent // agents in code by fingerprint
	ForGate                       bool                  // also score every agent for the pull request gate
}

// Built is a finished run.
type Built struct {
	Report *schema.Report
	Gate   []GateAgent // every agent scored for the gate, when ForGate
}

// Build is steps 4 to 6 of a run: it correlates the observations into
// agents, scores each, and finishes the report. lap, when set, is called after
// each step with its name.
func Build(g Gathered, lap func(step string)) (*Built, error) {
	if lap == nil {
		lap = func(string) {}
	}
	inputs := make([]correlate.Input, len(g.Observations))
	for i, obs := range g.Observations {
		inputs[i] = correlate.Input{Observation: obs, Owner: g.From[i].Claim, OwnerLooked: g.From[i].Looked}
	}
	found, err := correlate.Run(inputs, correlate.Options{At: g.At, Bundle: g.Bundle, State: g.State})
	if err != nil {
		return nil, fmt.Errorf("correlate: %w", err)
	}
	lap("correlate")

	read := readRoles(g.Sources)
	agents := make([]schema.Agent, 0, len(found.Agents))
	type gateInfo struct {
		facts   risk.Facts
		anchors []string
	}
	var forGate map[string]gateInfo
	if g.ForGate {
		forGate = map[string]gateInfo{}
	}
	for _, rec := range found.Agents {
		var a schema.Agent
		rec.Fill(&a)
		f, notChecked := factsOf(rec, g.Observations, g.From, read, g.Machine, g.InCode)
		risk.Assess(f, g.At).Fill(&a)
		// The score fills its own columns; the risks column is the run's.
		a.Risks = slices.Clone(f.Risks)
		a.NotChecked = sortedSet(append(a.NotChecked, notChecked...))
		agents = append(agents, a)
		if g.ForGate {
			forGate[a.ID] = gateInfo{facts: f, anchors: anchorsOf(rec.Members, g.Observations, g.From)}
		}
	}
	lap("score")

	stamp := g.At.Format(time.RFC3339)
	r := &schema.Report{
		SchemaVersion: schema.Version2,
		Collector:     g.Collector,
		ReportedAt:    stamp,
		Observations:  g.Observations,
		Tool:          &schema.Tool{Name: code.ToolName, Version: g.ToolVersion, Signatures: g.Bundle.Version},
		Run:           &schema.Run{ID: g.RunID, Part: 1, Parts: 1},
		Sources:       g.Sources,
		Agents:        agents,
		Setups:        g.Setups,
	}
	if nc := sortedSet(append(slices.Clone(g.NotCovered), found.NotCovered...)); len(nc) > 0 {
		if len(nc) > 64 {
			nc = nc[:64]
		}
		r.NotCovered = &nc
	}
	final := report.Finish(r, g.Catalog)
	lap("finish")
	built := &Built{Report: final}
	if g.ForGate {
		for _, a := range final.Agents {
			info, ok := forGate[a.ID]
			if !ok {
				continue
			}
			// The score for the gate reads no age. It fills its own columns and
			// replaces the not-checked list, so the report's list is merged back.
			c := a
			risk.AssessForGate(info.facts).Fill(&c)
			c.Risks = slices.Clone(info.facts.Risks)
			c.NotChecked = sortedSet(append(slices.Clone(c.NotChecked), a.NotChecked...))
			built.Gate = append(built.Gate, GateAgent{Agent: c, Anchors: info.anchors})
		}
	}
	return built, nil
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
func factsOf(rec correlate.Record, observations []schema.Observation, from []Source,
	read map[string][]string, machine *endpoint.Result, inCode map[string]code.Agent) (risk.Facts, []string) {
	roles := map[string]bool{}
	var codeAgents []code.Agent
	var fromMachine bool
	for _, m := range rec.Members {
		for _, role := range read[from[m].ID] {
			roles[role] = true
		}
		if a, ok := inCode[observations[m].Fingerprint]; ok {
			codeAgents = append(codeAgents, a)
		}
		if from[m].ID == "endpoint" {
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
	// This build judges no touches, so the column is never claimed.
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
