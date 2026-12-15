package endpoint

import (
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func fitAgent() schema.Observation {
	return schema.Observation{
		SchemaVersion: "2", Kind: schema.KindAgent, Collector: "discover-endpoint", Connector: "endpoint",
		Role: schema.RoleFound, Source: "device:dev-0142", ObservedAt: "2026-12-15T10:00:00Z",
		Layer: 2, AgentType: "code_agent", Name: "Codex", Fingerprint: "process:codex", Confidence: 90,
		Evidence: schema.Evidence{"kind": "process", "process": "codex", "path": "/home/olduser/x"},
		Keys:     []string{"device-name:dev-0142"},
	}
}

func TestFit(t *testing.T) {
	got, removed, ok := fit(fitAgent(), "dev-0142", reportNow)
	if !ok || removed != 1 {
		t.Fatalf("ok %v removed %d", ok, removed)
	}
	if _, has := got.Evidence["path"]; has || got.Evidence["process"] != "codex" {
		t.Errorf("evidence %v", got.Evidence)
	}

	part := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindPart, Collector: "discover-endpoint", Connector: "endpoint",
		Role: schema.RoleFound, Source: "device:dev-0142", ObservedAt: "2026-12-15T10:00:00Z", Confidence: 90,
		Evidence:   schema.Evidence{"kind": "file", "path": "~/.claude/settings.json"},
		Attributes: schema.Attributes{"part_type": "skill", "client": "claude", "scope": "skill", "name": "bad<name"},
	}
	if _, _, ok := fit(part, "dev-0142", reportNow); ok {
		t.Error("a part with a refused name was kept")
	}

	part.Attributes["name"] = "fine"
	part.Attributes["model"] = "bad<model"
	got, removed, ok = fit(part, "dev-0142", reportNow)
	if !ok || removed != 1 {
		t.Fatalf("optional attribute: ok %v removed %d", ok, removed)
	}
	if _, has := got.Attributes["model"]; has {
		t.Error("model kept")
	}

	lead := fitAgent()
	lead.Kind = schema.KindLead
	if _, _, ok := fit(lead, "dev-0142", reportNow); ok {
		t.Error("a lead without a person was kept")
	}
}
