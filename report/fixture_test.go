package report

import (
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/schema"
)

// fixedNow is the clock every test uses. The sample's report time may be
// ahead of the real clock.
var fixedNow = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

// sampleReport builds a report with example values: three listed agents (one
// in code, one on a device, one in the cloud), one unlisted agent, a part and
// a lead.
func sampleReport() *schema.Report {
	const repo = "repo:github.com/acme/agents"
	code := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindAgent, Collector: "discover", Source: repo,
		ObservedAt: "2026-12-15T09:00:00Z", Layer: 1, AgentType: "code_agent", Name: "support",
		Fingerprint: repo + ":src/agents/support.py#agt_1a2b3c4d", Confidence: 100,
		Evidence: schema.Evidence{"kind": "repo_file", "path": "src/agents/support.py", "start_line": 12,
			"sdk": "openai_agents", "language": "python"},
		Connector: "code", Role: schema.RoleFound,
		Keys: []string{"repo:github.com/acme/agents:src/agents/support.py#agt_1a2b3c4d"},
	}
	endpoint := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindAgent, Collector: "discover", Source: "device:ws-0142",
		ObservedAt: "2026-12-15T09:00:00Z", Layer: 2, AgentType: "coding_agent", Name: "Claude Code",
		Fingerprint: "process:claude", Confidence: 90,
		Evidence:  schema.Evidence{"kind": "installed_app", "app": "Claude", "version": "1.4.0"},
		Person:    "dana@corp.test",
		Connector: "endpoint", Role: schema.RoleFound, Keys: []string{"process-name:claude"},
	}
	cloud := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindAgent, Collector: "discover", Source: "cloud:acme-prod",
		ObservedAt: "2026-12-15T09:00:00Z", Layer: 3, AgentType: "builder_agent", Name: "Support Bot",
		Fingerprint: "platform:bedrock:ABCDE12345", Confidence: 95,
		Evidence:  schema.Evidence{"kind": "api_record", "provider": "aws", "endpoint": "/agents/{id}"},
		Connector: "aws", Role: schema.RoleFound, Keys: []string{"platform:bedrock:ABCDE12345"},
	}
	unlisted := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindAgent, Collector: "discover", Source: "device:ws-0177",
		ObservedAt: "2026-12-15T09:00:00Z", Layer: 2, AgentType: "personal_agent", Name: "Helper",
		Fingerprint: "process:helper", Confidence: 60,
		Evidence:  schema.Evidence{"kind": "installed_app", "app": "Helper", "version": "2.0.0"},
		Connector: "endpoint", Role: schema.RoleFound, Keys: []string{"process-name:helper"},
	}
	part := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindPart, Collector: "discover", Source: repo,
		ObservedAt: "2026-12-15T09:00:00Z", Confidence: 100,
		Evidence:  schema.Evidence{"kind": "repo_file", "path": ".claude/settings.json"},
		Connector: "code", Role: schema.RoleFound,
		Attributes: schema.Attributes{"part_type": "settings", "client": "claude-code", "scope": "project", "name": "settings"},
	}
	lead := schema.Observation{
		SchemaVersion: "2", Kind: schema.KindLead, Collector: "discover", Source: "device:ws-0142",
		ObservedAt: "2026-12-15T09:00:00Z", Layer: 4, AgentType: "personal_agent", Name: "Grok desktop app",
		Fingerprint: "process:grok-desktop", Confidence: 80,
		Evidence:  schema.Evidence{"kind": "installed_app", "app": "Grok", "version": "1.4.0"},
		Person:    "dana@corp.test",
		Connector: "endpoint", Role: schema.RoleFound, Keys: []string{"process-name:grok-desktop"},
	}
	score := func(n int) *int { return &n }
	agentOf := func(id string, o schema.Observation) schema.Agent {
		return schema.Agent{
			ID: id, Name: o.Name, AgentType: o.AgentType, Layer: o.Layer,
			Keys: o.Keys, PrimaryKey: o.Keys[0], Confidence: o.Confidence,
			Observations: []string{o.ContentSHA256()},
		}
	}
	a := agentOf("dsc_00000000000000a1", code)
	a.Score, a.Band, a.Action, a.Sources, a.Unowned = score(72), "high", "move_to_constrain", []string{"code"}, true
	b := agentOf("dsc_00000000000000b2", endpoint)
	b.Score, b.Band, b.ScorePartial = score(45), "medium", true
	b.NotChecked = []string{"risks", "touches"}
	b.Devices = []string{"ws-0142"}
	b.Sources = []string{"endpoint"}
	b.Owner = &schema.Owner{Person: "dana@corp.test", Via: "home_account", Strength: "weak"}
	c := agentOf("dsc_00000000000000c3", cloud)
	c.Score, c.Band, c.NotChecked, c.ThirdPartyOnly = score(20), "low", []string{"owner"}, true
	c.Sources = []string{"aws"}
	notCovered := []string{"gitlab"}
	return &schema.Report{
		SchemaVersion: "2", Collector: "discover", ReportedAt: "2026-12-15T09:00:00Z",
		Tool:         &schema.Tool{Name: "trustabl-discover", Version: "0.1.0", Signatures: "2026-11-30"},
		Observations: []schema.Observation{code, endpoint, cloud, unlisted, part, lead},
		Agents:       []schema.Agent{a, b, c},
		Sources: []schema.SourceEntry{
			{ID: "code", Roles: []string{"found", "risk"}, Status: "used", Tested: "live"},
			{ID: "endpoint", Roles: []string{"found"}, Status: "partial", Tested: "untested", Gaps: []string{"read_denied.browser"}},
			{ID: "okta", Roles: []string{"identity"}, Status: "failed", Tested: "untested", Problem: "credential_refused"},
			{ID: "entra", Roles: []string{"identity"}, Status: "not_connected", Tested: "untested"},
		},
		Setups:     []schema.Setup{{Repo: "github.com/acme/agents", Client: "claude-code", Findings: schema.Findings{High: 1}}},
		NotCovered: &notCovered,
	}
}

// sampleCatalog returns the connectors the recommendation tests choose from.
func sampleCatalog() []connector.Info {
	const (
		f = connector.RoleFound
		i = connector.RoleIdentity
		a = connector.RoleAccess
		r = connector.RoleRisk
		c = connector.RoleControl
	)
	return []connector.Info{
		{ID: "code", Category: connector.CategoryCode, Roles: []connector.Role{f, i, a, r}, Free: true},
		{ID: "endpoint", Category: connector.CategoryEndpoint, Roles: []connector.Role{f, i, a, c}, Free: true},
		{ID: "fleet", Category: connector.CategoryDevice, Roles: []connector.Role{f, c}, Free: true},
		{ID: "okta", Category: connector.CategoryIdentity, Roles: []connector.Role{i}},
		{ID: "google-workspace", Category: connector.CategorySaaS, Roles: []connector.Role{i, f}},
		{ID: "entra", Category: connector.CategoryIdentity, Roles: []connector.Role{i, a}},
		{ID: "github", Category: connector.CategoryCode, Roles: []connector.Role{f, i, a, r}, Free: true},
		{ID: "gitguardian", Category: connector.CategorySecurity, Roles: []connector.Role{r}},
		{ID: "agt", Roles: []connector.Role{c}, Free: true},
	}
}
