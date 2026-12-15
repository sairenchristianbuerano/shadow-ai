package schema

import (
	"io/fs"
	"reflect"
	"strings"
	"testing"
)

// agentFor is an agent observation as a tool builds it in memory.
func agentFor(source, fingerprint, person string, evidence Evidence) Observation {
	return Observation{
		SchemaVersion: Version2,
		Kind:          KindAgent,
		Collector:     "endpoint-osquery",
		Connector:     "endpoint",
		Role:          RoleFound,
		Source:        source,
		ObservedAt:    "2026-11-09T02:14:00Z",
		Layer:         2,
		AgentType:     "coding_agent",
		Name:          "Claude Code",
		Fingerprint:   fingerprint,
		Confidence:    90,
		Evidence:      evidence,
		Person:        person,
		Keys:          []string{"sig:claude@dev_0123456789abcdef"},
	}
}

func npmEvidence() Evidence {
	return Evidence{"kind": "npm_package", "package": "@anthropic-ai/claude-code", "version": "2.1.0"}
}

func inMemoryReport(machine string, observations ...Observation) *Report {
	return &Report{
		SchemaVersion: Version2,
		Collector:     "endpoint-osquery",
		ReportedAt:    "2026-11-09T02:15:00Z",
		Machine:       machine,
		Observations:  observations,
	}
}

func TestV1Form_RealMachineNames(t *testing.T) {
	for _, name := range []string{"Sams-MacBook-Pro.local", "DESKTOP-7QK2M1N", "ip-10-0-1-5.ec2.internal"} {
		t.Run(name, func(t *testing.T) {
			r := inMemoryReport(name, agentFor("device:"+name, "process:claude", "", npmEvidence()))
			r.ExpectedMachines = []string{name}
			out, refused := V1Form(r, testNow)
			requireEmpty(t, refused)
			requireNotNil(t, out)
			lower := strings.ToLower(name)
			assertEqual(t, lower, out.Machine)
			assertEqual(t, []string{lower}, out.ExpectedMachines)
			requireLen(t, out.Observations, 1)
			assertEqual(t, "device:"+lower, out.Observations[0].Source)

			raw, err := out.Canonical()
			requireNoError(t, err)
			back, again := ParseReportV1(raw, testNow)
			requireEmpty(t, again)
			requireNotNil(t, back)
			requireLen(t, back.Observations, 1)
		})
	}
}

func TestV1Form_LowercasesAddressesAndRepos(t *testing.T) {
	r := inMemoryReport("",
		agentFor("repo:GitHub.com/Acme/Agents", "repo:GitHub.com/Acme/Agents:src/Agent.py#agt_1", "Dana@Corp.Test", npmEvidence()),
		agentFor("idp:okta", "oauth:0oa19bntll839dKi6698:Dana@Corp.Test", "", Evidence{"kind": "oauth_grant", "provider": "okta", "client_id": "0oa19bntll839dKi6698"}),
		agentFor("device:lp-0142", "process:claude", "", Evidence{"kind": "network_connection", "host": "API.Example.COM", "port": 443}),
		agentFor("device:lp-0142", "process:claude", "", Evidence{"kind": "agent_card", "host": "Agent.Example.COM", "signature": "unsigned"}),
		agentFor("cluster:prod-1", "process:claude", "", Evidence{"kind": "workload", "workload": "web", "source": "GitHub.com/Acme/Agents"}),
		agentFor("platform:copilot-studio", "platform:copilot-studio:cr123_hrHelper", "", Evidence{"kind": "platform_record",
			"platform": "copilot-studio", "agent_id": "cr123_hrHelper", "knowledge": []string{"sharepoint:Contoso.SharePoint.com", "files"}}),
	)
	out, refused := V1Form(r, testNow)
	requireEmpty(t, refused)
	requireLen(t, out.Observations, 6)
	assertEqual(t, "dana@corp.test", out.Observations[0].Person)
	assertEqual(t, "repo:github.com/acme/agents:src/Agent.py#agt_1", out.Observations[0].Fingerprint)
	assertEqual(t, "oauth:0oa19bntll839dKi6698:dana@corp.test", out.Observations[1].Fingerprint)
	assertEqual(t, "api.example.com", out.Observations[2].Evidence["host"])
	assertEqual(t, "agent.example.com", out.Observations[3].Evidence["host"])
	assertEqual(t, "github.com/acme/agents", out.Observations[4].Evidence["source"])
	assertEqual(t, []string{"files", "sharepoint:contoso.sharepoint.com"}, out.Observations[5].Evidence["knowledge"])
	for _, o := range out.Observations {
		assertEqual(t, Version1, o.SchemaVersion)
		assertEqual(t, "", o.Connector+o.Role)
		assertEmpty(t, o.Keys)
	}
}

func TestV1Form_LeavesOutWhatCannotFit(t *testing.T) {
	api := Evidence{"kind": "api_record", "provider": "okta", "endpoint": "/v1/apps"}
	device := Observation{
		SchemaVersion: Version2, Kind: KindDevice, Collector: "endpoint-osquery", Connector: "endpoint", Role: RoleFound,
		Source: "device:lp-0142", ObservedAt: "2026-11-09T02:14:00Z", Confidence: 90,
		Evidence:   Evidence{"kind": "npm_package", "package": "x"},
		Attributes: Attributes{"device": "lp-0142"},
	}
	r := inMemoryReport("",
		agentFor("idp:okta", "process:claude", "", npmEvidence()),
		agentFor("idp:okta", "process:claude", "", api),
		device,
	)
	out, refused := V1Form(r, testNow)
	requireLen(t, refused, 1)
	assertEqual(t, Refusal{Index: 1, Field: "evidence.kind", Reason: ReasonUnknownValue}, refused[0])
	requireLen(t, out.Observations, 1)
}

// A lead for a candidate repo may go without a person in version 2. Version 1
// needs the person, so the v1 form leaves the lead out and counts it.
func TestV1Form_LeavesOutACandidateRepoLeadWithoutPerson(t *testing.T) {
	lead := Observation{
		SchemaVersion: Version2, Kind: KindLead, Collector: "endpoint-osquery", Connector: "code", Role: RoleFound,
		Source: "repo:github.com/acme/agents", ObservedAt: "2026-11-09T02:14:00Z",
		Layer: 1, AgentType: "code_agent", Name: "github.com/acme/agents",
		Fingerprint: "repo:github.com/acme/agents:pyproject.toml", Confidence: 50,
		Evidence: Evidence{"kind": "repo_file", "path": "pyproject.toml"},
		Keys:     []string{"repo:github.com/acme/agents"},
	}
	agent := agentFor("device:lp-0142", "process:claude", "", npmEvidence())
	agent.Keys = []string{"process-name:claude"}
	r := inMemoryReport("", lead, agent)

	raw, err := r.Canonical()
	requireNoError(t, err)
	_, refusedV2 := ParseReport(raw, testNow)
	requireEmpty(t, refusedV2)

	out, refused := V1Form(r, testNow)
	assertEqual(t, []Refusal{{Index: 0, Field: "person", Reason: ReasonLeadPerson}}, refused)
	requireLen(t, out.Observations, 1)
	assertEqual(t, KindAgent, out.Observations[0].Kind)

	lead.Person = "dana@corp.test"
	out, refused = V1Form(inMemoryReport("", lead), testNow)
	requireEmpty(t, refused)
	requireLen(t, out.Observations, 1)
	assertEqual(t, "dana@corp.test", out.Observations[0].Person)
}

func TestV1Form_NoAgentObservations(t *testing.T) {
	set, err := GoldenSet(Version2)
	requireNoError(t, err)
	raw, err := fs.ReadFile(set, "report-identity-org.json")
	requireNoError(t, err)
	r, refused := ParseReport(raw, testNow)
	requireEmpty(t, refused)
	out, refused := V1Form(r, testNow)
	requireEmpty(t, refused)
	requireNotNil(t, out)
	b, err := out.Canonical()
	requireNoError(t, err)
	assertContains(t, string(b), `"observations":[]`)
	assertNotContains(t, string(b), `"observations":null`)
}

func TestV1Form_BadCollectorRefusesWhole(t *testing.T) {
	r := inMemoryReport("", agentFor("idp:okta", "process:claude", "", npmEvidence()))
	r.Collector = "Not A Collector"
	out, refused := V1Form(r, testNow)
	assertNil(t, out)
	assertEqual(t, []Refusal{{Index: WholeReport, Field: "collector", Reason: ReasonShape}}, refused)

	r = inMemoryReport("", agentFor("idp:okta", "process:claude", "", npmEvidence()))
	r.ReportedAt = "yesterday"
	out, refused = V1Form(r, testNow)
	assertNil(t, out)
	requireLen(t, refused, 1)
	assertEqual(t, "reported_at", refused[0].Field)
	assertEqual(t, WholeReport, refused[0].Index)
}

func TestV1Form_LeavesOutReportFieldsV1Refuses(t *testing.T) {
	lag := 8 * 86400
	notCovered := []string{"gitlab", "Bad Gap"}
	r := inMemoryReport("bad machine", agentFor("idp:okta", "process:claude", "", npmEvidence()))
	r.IntervalSeconds = 5
	r.LagSeconds = &lag
	r.ExpectedMachines = []string{"lp-0142", "bad machine"}
	r.NotCovered = &notCovered
	out, refused := V1Form(r, testNow)
	requireNotNil(t, out)
	assertEqual(t, "", out.Machine)
	assertEqual(t, 0, out.IntervalSeconds)
	assertNil(t, out.LagSeconds)
	assertEqual(t, []string{"lp-0142"}, out.ExpectedMachines)
	requireNotNil(t, out.NotCovered)
	assertEqual(t, []string{"gitlab"}, *out.NotCovered)
	got := map[string]string{}
	for _, f := range refused {
		assertEqual(t, WholeReport, f.Index)
		got[f.Field] = f.Reason
	}
	assertEqual(t, map[string]string{
		"machine": ReasonDevice, "interval_seconds": ReasonInterval, "lag_seconds": ReasonLag,
		"expected_machines": ReasonDevice, "not_covered": ReasonShape,
	}, got)
	requireLen(t, out.Observations, 1)
}

// raiseToV2 is a version 1 golden report as a tool would hold it: version 2
// everywhere, a connector and role on each observation, a device observation
// added, and a tool block.
func raiseToV2(t *testing.T, name string) *Report {
	t.Helper()
	r, refused := ParseReportV1(readGolden(t, name), testNow)
	requireEmpty(t, refused)
	requireNotNil(t, r)
	r.SchemaVersion = Version2
	for i := range r.Observations {
		r.Observations[i].SchemaVersion = Version2
		r.Observations[i].Connector = "golden"
		r.Observations[i].Role = RoleFound
	}
	r.Observations = append(r.Observations, Observation{
		SchemaVersion: Version2, Kind: KindDevice, Collector: r.Collector, Connector: "golden", Role: RoleFound,
		Source: "idp:okta", ObservedAt: "2026-11-09T02:14:00Z", Confidence: 90,
		Evidence:   Evidence{"kind": "npm_package", "package": "x"},
		Attributes: Attributes{"device": "lp-0142"},
	})
	r.Tool = &Tool{Name: "trustabl-discover", Version: "dev"}
	return r
}

func TestV1Form_RoundTripsV1Golden(t *testing.T) {
	entries, err := fs.ReadDir(goldenV1(t), ".")
	requireNoError(t, err)
	found := 0
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "report-") {
			continue
		}
		found++
		t.Run(e.Name(), func(t *testing.T) {
			raised := raiseToV2(t, e.Name())
			raw, err := raised.Canonical()
			requireNoError(t, err)
			_, refused := ParseReport(raw, testNow)
			requireEmpty(t, refused, "the raised report is a valid version 2 report")

			out, refused := V1Form(raised, testNow)
			requireEmpty(t, refused)
			requireNotNil(t, out)
			b, err := out.Canonical()
			requireNoError(t, err)
			assertEqual(t, string(readGolden(t, e.Name())), string(b)+"\n")
		})
	}
	assertEqual(t, 4, found)
}

func TestV1Form_DoesNotChangeInput(t *testing.T) {
	build := func() *Report {
		lag := 60
		notCovered := []string{"gitlab", "Bad Gap"}
		r := inMemoryReport("Sams-MacBook-Pro.local",
			agentFor("device:Sams-MacBook-Pro.local", "repo:GitHub.com/Acme/Agents:src/Agent.py#agt_1", "Dana@Corp.Test",
				Evidence{"kind": "network_connection", "host": "API.Example.COM", "port": 443}),
			agentFor("idp:okta", "process:claude", "", Evidence{"kind": "api_record", "provider": "okta", "endpoint": "/v1"}),
			Observation{
				SchemaVersion: Version2, Kind: KindDevice, Collector: "endpoint-osquery", Connector: "endpoint", Role: RoleFound,
				Source: "device:Sams-MacBook-Pro.local", ObservedAt: "2026-11-09T02:14:00Z", Confidence: 90,
				Evidence:   Evidence{"kind": "npm_package", "package": "x", "tags": []string{"B", "A"}},
				Keys:       []string{"device-name:Sams-MacBook-Pro.local"},
				Attributes: Attributes{"device": "Sams-MacBook-Pro.local", "posture_failed": []string{"b", "a"}},
			},
		)
		r.LagSeconds = &lag
		r.ExpectedMachines = []string{"DESKTOP-7QK2M1N", "Bad Machine"}
		r.NotCovered = &notCovered
		r.Tool = &Tool{Name: "trustabl-discover", Version: "dev"}
		return r
	}
	input := build()
	_, refused := V1Form(input, testNow)
	requireNotEmpty(t, refused)
	if !reflect.DeepEqual(build(), input) {
		t.Fatal("V1Form changed its input")
	}
}
