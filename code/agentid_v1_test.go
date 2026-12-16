package code

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// testdata/v1-agent-ids.json is an Analyzer scan that holds only agents:
// made-up declarations in the shapes the id has to survive (an empty name, a
// name with "|", a name with an accent, a path with a space, Windows paths,
// and same-key declarations listed out of file order). Each entry also holds
// v1_id, the id Trustabl's V1 tools give that agent for the same input,
// ordinal included. A repo's agent is known by
// repo:<host/path>:<file>#<agent id>, so an agent keeps its Console record
// only if its id is the V1 id. If this test fails, the formula changed: fix
// the code, not the data.
func TestAgentID_MatchesV1(t *testing.T) {
	data, err := os.ReadFile("testdata/v1-agent-ids.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Agents []struct {
			SDK       string `json:"sdk"`
			Class     string `json:"class"`
			FilePath  string `json:"file_path"`
			StartLine int    `json:"start_line"`
			Name      string `json:"name"`
			V1ID      string `json:"v1_id"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if len(want.Agents) == 0 {
		t.Fatal("no agents in the test data")
	}

	// AgentID alone gives the V1 id without its ordinal.
	for _, w := range want.Agents {
		key, _, _ := strings.Cut(w.V1ID, "-")
		if got := AgentID(w.SDK, w.Class, w.FilePath, w.Name); got != key {
			t.Errorf("AgentID(%q, %q, %q, %q) = %s, V1 gives %s", w.SDK, w.Class, w.FilePath, w.Name, got, key)
		}
	}

	// Reading the scan numbers same-key agents in file order, as V1 does.
	a, err := decodeAnalysis(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Agents) != len(want.Agents) {
		t.Fatalf("read %d agents, want %d", len(a.Agents), len(want.Agents))
	}
	type pos struct {
		path string
		line int
	}
	got := map[pos]string{}
	for _, ag := range a.Agents {
		got[pos{ag.Path, ag.StartLine}] = ag.ID
	}
	for _, w := range want.Agents {
		p := pos{slashPath(w.FilePath), w.StartLine}
		if got[p] != w.V1ID {
			t.Errorf("agent at %s:%d has id %q, V1 gives %s", p.path, p.line, got[p], w.V1ID)
		}
	}
}
