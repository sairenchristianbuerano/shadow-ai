package schema

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRepoName(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/acme-agents/support-agent":      "github.com/acme-agents/support-agent",
		"https://github.com/Acme-Agents/Support-Agent.git/": "github.com/acme-agents/support-agent",
		"git@github.com:acme/agent.git":                     "github.com/acme/agent",
		"github.com/acme/agent":                             "github.com/acme/agent",
		"https://gitlab.com/group/sub/agent":                "gitlab.com/group/sub/agent",
	} {
		got, ok := RepoName(raw)
		assertTrue(t, ok, raw)
		assertEqual(t, want, got, raw)
	}
	for _, bad := range []string{
		"", "https://github.com/acme", "https://user:pw@github.com/acme/agent", "https://github.com:8443/acme/agent",
		"https://github.com/acme/agent?ref=main", "file:///srv/acme/agent", "not a repo", "https://github.com/acme/agent#x",
	} {
		_, ok := RepoName(bad)
		assertFalse(t, ok, bad)
	}
}

// A workload's evidence may name the repo its image was built from, as host and path
// only; an image may sit on a registry with a port.
func TestParseReport_AWorkloadNamesItsSourceRepo(t *testing.T) {
	sha := strings.Repeat("cd", 32)
	report := func(evidence map[string]any) []byte {
		o := map[string]any{
			"schema_version": "1", "kind": KindAgent, "collector": "cluster-kubernetes", "source": "cluster:prod-1",
			"observed_at": "2026-11-09T02:14:00Z", "layer": 2, "agent_type": "workload", "name": "support-agent",
			"fingerprint": "image:sha256:" + sha, "confidence": 90, "evidence": evidence,
		}
		raw, err := json.Marshal(map[string]any{"schema_version": "1", "collector": "cluster-kubernetes", "reported_at": "2026-11-09T02:15:00Z", "observations": []any{o}})
		requireNoError(t, err)
		return raw
	}
	now := time.Date(2026, 11, 9, 2, 15, 0, 0, time.UTC)
	ok := map[string]any{"kind": "workload", "workload": "deployment/support-agent", "cluster": "prod-1", "namespace": "agents",
		"image": "l11-registry:5000/support-agent@sha256:" + sha, "source": "github.com/acme-agents/support-agent"}
	_, refused := ParseReport(report(ok), now)
	assertEmpty(t, refused)

	for _, source := range []string{"https://github.com/acme/agent", "github.com/Acme/Agent", "github.com/acme", "github.com/acme/agent?x=1"} {
		bad := map[string]any{"kind": "workload", "workload": "deployment/support-agent", "source": source}
		_, refused := ParseReport(report(bad), now)
		assertNotEmpty(t, refused, source)
	}
}
