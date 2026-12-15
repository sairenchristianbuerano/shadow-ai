package risk

import (
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// Next steps for an agent.
const (
	ActionMoveToConstrain  = "move_to_constrain"
	ActionProposeIsolation = "propose_isolation"
	ActionManageInTrustabl = "manage_in_trustabl"
)

// Isolation readiness levels written so far. Levels 4 and 5 need a policy
// draft made from the code, so nothing writes them yet.
const (
	ReadinessFound   = 1
	ReadinessRuntime = 2
	ReadinessSource  = 3
)

// Governance states a Console keeps for an agent.
const (
	ConsoleDiscovered          = "discovered"
	ConsoleOwned               = "owned"
	ConsolePolicyApproved      = "policy_approved"
	ConsoleGovernedInPlace     = "governed_in_place"
	ConsoleGovernedInOpenShell = "governed_in_openshell"
	ConsoleRetired             = "retired"
)

// consoleStages maps a Console state to a stage. An approved policy that
// nothing enforces constrains nothing, so policy_approved is unconstrained. A
// retired agent has no stage while it stays gone.
var consoleStages = map[string]string{
	ConsoleDiscovered:          StageUnconstrained,
	ConsoleOwned:               StageUnconstrained,
	ConsolePolicyApproved:      StageUnconstrained,
	ConsoleGovernedInPlace:     StageConstrained,
	ConsoleGovernedInOpenShell: StageIsolated,
	ConsoleRetired:             "",
}

// ConsoleStage gives the stage for a Console state. ok is false for a state
// the package does not know.
func ConsoleStage(state string) (stage string, ok bool) {
	stage, ok = consoleStages[state]
	return stage, ok
}

// Result is what the package works out about one agent.
type Result struct {
	Score      int
	Band       string
	Factors    []schema.Factor
	Partial    bool
	NotChecked []string
	Stage      string
	Control    *schema.Control
	Isolation  *schema.Isolation
	Action     string
}

// Assess scores one agent. now is the time the run started, which is the
// report's reported_at.
func Assess(f Facts, now time.Time) Result {
	return assess(f, now, true)
}

// AssessForGate is Assess without time_ungoverned, for a pull request gate: an
// agent is judged by what it is, never by its age.
func AssessForGate(f Facts) Result {
	return assess(f, time.Time{}, false)
}

func assess(f Facts, now time.Time, withAge bool) Result {
	g := controlOf(f.Controls)
	s := scoreOf(f, g.strength, now, withAge)
	if f.Retired {
		return Result{Score: 0, Band: BandLow, Factors: s.factors}
	}
	var notChecked []string
	notChecked = append(notChecked, s.unchecked...)
	notChecked = append(notChecked, g.notChecked...)
	return Result{
		Score:      s.score,
		Band:       Band(s.score),
		Factors:    s.factors,
		Partial:    s.partial,
		NotChecked: notChecked,
		Stage:      g.stage,
		Control:    g.control,
		Isolation:  &schema.Isolation{Level: readiness(f), Source: f.Repo},
		Action:     nextStep(f, g.strength, s.score),
	}
}

// readiness gives the isolation readiness: 3 when the source repo and the
// framework are known, 2 when the runtime is known, else 1.
func readiness(f Facts) int {
	switch {
	case f.Repo != "" && f.FrameworkDetected:
		return ReadinessSource
	case f.RuntimeKnown:
		return ReadinessRuntime
	}
	return ReadinessFound
}

// nextStep picks the next step for an agent that is not yet isolated: propose
// isolation when nothing can enforce a control or the score is still high,
// else manage it in Trustabl once it is constrained, else move it to a
// constrained stage. A coding agent on a person's machine is never sent to
// isolation: it is controlled where it runs and never moved into a sandbox.
func nextStep(f Facts, strength, score int) string {
	codingOnMachine := f.AgentType == "coding_agent" && f.OnPersonsMachine
	if strength < 4 && (!f.EnforcementPoint || score >= 70) && !codingOnMachine {
		return ActionProposeIsolation
	}
	if strength >= 2 {
		return ActionManageInTrustabl
	}
	return ActionMoveToConstrain
}
