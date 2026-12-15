package code

import "testing"

func TestAgentID_KnownVectors(t *testing.T) {
	cases := []struct{ sdk, class, path, name, want string }{
		{"openai_agents", "Agent", "src/agents/support.py", "support_agent", "agt_27b7c9b0"},
		{"openai_agents", "Agent", "src/agents/support.py", "", "agt_f7e7b7d2"},
		{"claude_agent_sdk", "AgentDefinition", `agents\review.ts`, "reviewer", "agt_d08ab83e"},
		{"google_adk", "LlmAgent", "app/agent.py", "root_agent", "agt_51350c58"},
	}
	for _, c := range cases {
		if got := AgentID(c.sdk, c.class, c.path, c.name); got != c.want {
			t.Errorf("AgentID(%q,%q,%q,%q) = %s, want %s", c.sdk, c.class, c.path, c.name, got, c.want)
		}
	}
}

func TestAssignIDs_OrdinalsFollowFileOrder(t *testing.T) {
	mk := func(line int) Agent {
		return Agent{ID: AgentID("openai_agents", "Agent", "src/agents/triage.py", ""), Path: "src/agents/triage.py", StartLine: line}
	}
	got := []Agent{mk(40), mk(5)}
	assignIDs(got)
	if got[0].StartLine != 5 || got[0].ID != "agt_53c59c21" || got[1].StartLine != 40 || got[1].ID != "agt_53c59c21-2" {
		t.Fatalf("ids: %+v", got)
	}
	swapped := []Agent{mk(5), mk(40)}
	assignIDs(swapped)
	if swapped[0].ID != got[0].ID || swapped[1].ID != got[1].ID {
		t.Fatalf("input order changed ids: %+v", swapped)
	}
	three := []Agent{mk(40), mk(90), mk(5)}
	assignIDs(three)
	if three[2].ID != "agt_53c59c21-3" || three[2].StartLine != 90 {
		t.Fatalf("third: %+v", three)
	}
}
