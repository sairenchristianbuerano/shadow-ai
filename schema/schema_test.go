package schema

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// testNow is the clock the parse tests read times against.
var testNow = time.Date(2026, 11, 9, 3, 0, 0, 0, time.UTC)

// goodObservation is an observation every rule accepts, for a test to change
// one thing in.
func goodObservation() map[string]any {
	return map[string]any{
		"schema_version": "1",
		"kind":           "agent",
		"collector":      "endpoint-osquery",
		"source":         "device:lp-0142",
		"observed_at":    "2026-11-09T02:14:00Z",
		"layer":          2,
		"agent_type":     "coding_agent",
		"name":           "Claude Code",
		"fingerprint":    "process:claude",
		"confidence":     90,
		"evidence":       map[string]any{"kind": "npm_package", "package": "@anthropic-ai/claude-code", "version": "2.1.0"},
		"person":         "dana@corp.test",
	}
}

// reportBody is a report's bytes around the given observations.
func reportBody(t *testing.T, observations ...map[string]any) []byte {
	t.Helper()
	list := make([]any, len(observations))
	for i, o := range observations {
		list[i] = o
	}
	return mustJSON(t, map[string]any{
		"schema_version": "1",
		"collector":      "endpoint-osquery",
		"reported_at":    "2026-11-09T02:15:00Z",
		"observations":   list,
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	requireNoError(t, err)
	return b
}

// One observation, changed one way, is refused for one field and one reason,
// and the report's other observation still gets through.
func TestParseReport_RefusesEachMalformedObservationWithAReason(t *testing.T) {
	without := func(field string) func(map[string]any) {
		return func(o map[string]any) { delete(o, field) }
	}
	set := func(field string, v any) func(map[string]any) {
		return func(o map[string]any) { o[field] = v }
	}
	evidence := func(v map[string]any) func(map[string]any) {
		return func(o map[string]any) { o["evidence"] = v }
	}
	sha := strings.Repeat("9f", 32)

	cases := []struct {
		name   string
		change func(map[string]any)
		field  string
		reason string
	}{
		{"no version", without("schema_version"), "schema_version", ReasonMissing},
		{"no kind", without("kind"), "kind", ReasonMissing},
		{"no collector", without("collector"), "collector", ReasonMissing},
		{"no source", without("source"), "source", ReasonMissing},
		{"no time", without("observed_at"), "observed_at", ReasonMissing},
		{"no layer", without("layer"), "layer", ReasonMissing},
		{"no type", without("agent_type"), "agent_type", ReasonMissing},
		{"no name", without("name"), "name", ReasonMissing},
		{"no fingerprint", without("fingerprint"), "fingerprint", ReasonMissing},
		{"no confidence", without("confidence"), "confidence", ReasonMissing},
		{"no evidence", without("evidence"), "evidence", ReasonMissing},

		{"another version", set("schema_version", "2"), "schema_version", ReasonVersion},
		{"another collector", set("collector", "okta"), "collector", ReasonNotTheReports},
		{"an unknown kind", set("kind", "thing"), "kind", ReasonUnknownValue},
		{"an unknown type", set("agent_type", "robot"), "agent_type", ReasonUnknownValue},
		{"a layer out of range", set("layer", 5), "layer", ReasonLayer},
		{"a layer as text", set("layer", "2"), "layer", ReasonWholeNumber},
		{"confidence as a fraction", set("confidence", 0.9), "confidence", ReasonWholeNumber},
		{"confidence out of range", set("confidence", 101), "confidence", ReasonConfidence},
		{"a name as a number", set("name", 7), "name", ReasonString},
		{"a name with a line break", set("name", "Claude\nCode"), "name", ReasonShape},
		{"a name holding JSON", set("name", `{"apiKey":"x"}`), "name", ReasonShape},
		{"a very long name", set("name", strings.Repeat("a b ", 60)), "name", ReasonTooLong},
		{"a person with no address", set("person", "dana"), "person", ReasonAddress},
		{"a person in capitals", set("person", "Dana@corp.test"), "person", ReasonAddress},
		{"an organization named in the body", set("organization_id", "2f1c0f9e-6b57-4a7e-9a55-3f6f6f0d1a11"), "organization_id", ReasonNotInSchema},

		{"a local time", set("observed_at", "2026-11-09T10:14:00+08:00"), "observed_at", ReasonTime},
		{"not a time", set("observed_at", "yesterday"), "observed_at", ReasonTime},
		{"a fraction of a second", set("observed_at", "2026-11-09T02:14:00.000Z"), "observed_at", ReasonTime},
		{"a time in evidence with a fraction", evidence(map[string]any{"kind": "log_event", "provider": "okta", "event": "user.session.start", "at": "2026-11-08T12:00:00.000Z"}), "evidence.at", ReasonTime},
		{"a time in the future", set("observed_at", "2026-11-09T04:00:00Z"), "observed_at", ReasonFuture},
		{"a time before there were agents", set("observed_at", "1999-01-01T00:00:00Z"), "observed_at", ReasonTooOld},

		{"a source with no scheme", set("source", "lp-0142"), "source", ReasonSource},
		{"a device in capitals", set("source", "device:LP-0142"), "source", ReasonDevice},

		{"the sample fingerprint", set("fingerprint", "process:claude:sha256:9f2c"), "fingerprint", ReasonFingerprint},
		{"an unknown fingerprint", set("fingerprint", "guess:claude"), "fingerprint", ReasonFingerprint},
		{"a short digest", set("fingerprint", "binary:sha256:9f2c"), "fingerprint", ReasonFingerprint},
		{"a digest in capitals", set("fingerprint", "image:sha256:"+strings.ToUpper(sha)), "fingerprint", ReasonFingerprint},
		{"an absolute repo path", set("fingerprint", "repo:github.com/acme/agents:/src/a.py"), "fingerprint", ReasonFingerprint},
		{"a repo path that climbs", set("fingerprint", "repo:github.com/acme/agents:src/../a.py"), "fingerprint", ReasonFingerprint},
		{"a repo in capitals", set("fingerprint", "repo:github.com/Acme/agents:a.py"), "fingerprint", ReasonFingerprint},
		{"a repo with .git", set("fingerprint", "repo:github.com/acme/agents.git:a.py"), "fingerprint", ReasonFingerprint},
		{"a repo name too long for its column", set("fingerprint", "repo:github.com/acme/"+strings.Repeat("a", 240)+":a.py"), "fingerprint", ReasonFingerprint},
		{"an oauth user in capitals", set("fingerprint", "oauth:0oa19bntll839dKi6698:Dana@corp.test"), "fingerprint", ReasonFingerprint},
		{"an oauth user with no address", set("fingerprint", "oauth:0oa19bntll839dKi6698:dana"), "fingerprint", ReasonFingerprint},
		{"a platform with spaces", set("fingerprint", "platform:copilot studio:abc"), "fingerprint", ReasonFingerprint},

		{"evidence that is not an object", set("evidence", "npm"), "evidence", ReasonObject},
		{"evidence with no kind", evidence(map[string]any{"package": "x"}), "evidence.kind", ReasonMissing},
		{"evidence of an unknown kind", evidence(map[string]any{"kind": "screenshot"}), "evidence.kind", ReasonUnknownValue},
		{"evidence missing its subject", evidence(map[string]any{"kind": "npm_package", "version": "2.1.0"}), "evidence.package", ReasonMissing},
		{"file contents", evidence(map[string]any{"kind": "file", "path": "~/.claude/settings.json", "content": "{}"}), "evidence.content", ReasonNotInSchema},
		{"a raw log line", evidence(map[string]any{"kind": "log_event", "provider": "okta", "event": "user.session.start", "line": "raw"}), "evidence.line", ReasonNotInSchema},
		{"a token's value", evidence(map[string]any{"kind": "oauth_grant", "provider": "okta", "client_id": "abc", "token": "abc"}), "evidence.token", ReasonNotInSchema},
		{"a command line", evidence(map[string]any{"kind": "process", "process": "claude", "cmdline": "claude --key=x"}), "evidence.cmdline", ReasonNotInSchema},
		{"a whole URL", evidence(map[string]any{"kind": "network_connection", "host": "https://api.anthropic.com/v1/messages"}), "evidence.host", ReasonShape},
		{"a home directory written out", evidence(map[string]any{"kind": "file", "path": "/Users/dana/.claude/settings.json"}), "evidence.path", ReasonHomePath},
		{"a Windows home directory", evidence(map[string]any{"kind": "file", "path": "C:/Users/dana/.claude/settings.json"}), "evidence.path", ReasonHomePath},
		{"a Linux home directory", evidence(map[string]any{"kind": "file", "path": "/home/dana/.claude/settings.json"}), "evidence.path", ReasonHomePath},
		{"a home directory in another case", evidence(map[string]any{"kind": "file", "path": "c:/users/dana/.cursor/mcp.json"}), "evidence.path", ReasonHomePath},
		{"a home directory through WSL", evidence(map[string]any{"kind": "file", "path": "/mnt/c/Users/dana/.cursor/mcp.json"}), "evidence.path", ReasonHomePath},
		{"a home directory on another volume", evidence(map[string]any{"kind": "file", "path": "/Volumes/Data/Users/dana/.claude/settings.json"}), "evidence.path", ReasonHomePath},
		{"a home directory under var", evidence(map[string]any{"kind": "file", "path": "/var/home/dana/.claude/settings.json"}), "evidence.path", ReasonHomePath},
		{"a backslash path", evidence(map[string]any{"kind": "file", "path": `~\.claude\settings.json`}), "evidence.path", ReasonPath},
		{"a path that climbs", evidence(map[string]any{"kind": "file", "path": "~/../secrets"}), "evidence.path", ReasonPath},
		{"a relative local path", evidence(map[string]any{"kind": "file", "path": ".claude/settings.json"}), "evidence.path", ReasonPath},
		{"an absolute repo file", evidence(map[string]any{"kind": "repo_file", "path": "/src/a.py"}), "evidence.path", ReasonRepoPath},
		{"a line that is no number", evidence(map[string]any{"kind": "repo_file", "path": "src/a.py", "start_line": "12"}), "evidence.start_line", ReasonWholeNumber},
		{"a short digest in evidence", evidence(map[string]any{"kind": "file", "path": "~/a", "sha256": "9f2c"}), "evidence.sha256", ReasonShape},
		{"a port out of range", evidence(map[string]any{"kind": "network_connection", "host": "api.anthropic.com", "port": 70000}), "evidence.port", ReasonShape},
		{"scopes that are no list", evidence(map[string]any{"kind": "oauth_grant", "provider": "okta", "client_id": "abc", "scopes": "read"}), "evidence.scopes", ReasonList},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := goodObservation()
			c.change(bad)
			report, refused := ParseReport(reportBody(t, goodObservation(), bad), testNow)
			requireNotNil(t, report)
			assertLen(t, report.Observations, 1, "the good one gets through")
			requireLen(t, refused, 1)
			assertEqual(t, Refusal{Index: 1, Field: c.field, Reason: c.reason}, refused[0])
		})
	}
}

// A problem with the report itself refuses all of it.
func TestParseReport_RefusesAMalformedReportWhole(t *testing.T) {
	good := func() map[string]any {
		return map[string]any{
			"schema_version": "1",
			"collector":      "endpoint-osquery",
			"reported_at":    "2026-11-09T02:15:00Z",
			"observations":   []any{},
		}
	}
	requireEmpty(t, mustRefused(t, good()), "the base report is good")

	cases := []struct {
		name   string
		change func(map[string]any)
		field  string
		reason string
	}{
		{"no version", func(r map[string]any) { delete(r, "schema_version") }, "schema_version", ReasonMissing},
		{"another version", func(r map[string]any) { r["schema_version"] = "2" }, "schema_version", ReasonVersion},
		{"no collector", func(r map[string]any) { delete(r, "collector") }, "collector", ReasonMissing},
		{"a collector in capitals", func(r map[string]any) { r["collector"] = "Endpoint" }, "collector", ReasonShape},
		{"no time", func(r map[string]any) { delete(r, "reported_at") }, "reported_at", ReasonMissing},
		{"a future time", func(r map[string]any) { r["reported_at"] = "2027-01-01T00:00:00Z" }, "reported_at", ReasonFuture},
		{"no list", func(r map[string]any) { delete(r, "observations") }, "observations", ReasonMissing},
		{"a list that is not one", func(r map[string]any) { r["observations"] = "none" }, "observations", ReasonList},
		{"an organization named", func(r map[string]any) { r["organization_id"] = "x" }, "organization_id", ReasonNotInSchema},
		{"a machine in capitals", func(r map[string]any) { r["machine"] = "LP-0142" }, "machine", ReasonDevice},
		{"an interval too short", func(r map[string]any) { r["interval_seconds"] = 5 }, "interval_seconds", ReasonInterval},
		{"a roster of bad names", func(r map[string]any) { r["expected_machines"] = []any{"lp-0142", "LP 2"} }, "expected_machines", ReasonDevice},
		{"gaps that are not names", func(r map[string]any) { r["not_covered"] = []any{"git lab"} }, "not_covered", ReasonShape},
		{"too long a roster", func(r map[string]any) {
			list := make([]any, maxExpectedMachines+1)
			for i := range list {
				list[i] = "lp-1"
			}
			r["expected_machines"] = list
		}, "expected_machines", ReasonTooMany},
		{"too many gaps", func(r map[string]any) {
			list := make([]any, maxNotCovered+1)
			for i := range list {
				list[i] = "gitlab"
			}
			r["not_covered"] = list
		}, "not_covered", ReasonTooMany},
		{"a null machine", func(r map[string]any) { r["machine"] = nil }, "machine", ReasonString},
		{"a null list", func(r map[string]any) { r["observations"] = nil }, "observations", ReasonList},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := good()
			c.change(bad)
			report, refused := ParseReportV1(mustJSON(t, bad), testNow)
			assertNil(t, report)
			requireLen(t, refused, 1)
			assertEqual(t, Refusal{Index: WholeReport, Field: c.field, Reason: c.reason}, refused[0])
		})
	}

	for name, body := range map[string]string{
		"not JSON":      "not json",
		"not an object": "[1]",
		"trailing data": `{"schema_version":"1"} {"more":1}`,
		"empty":         "",
	} {
		t.Run(name, func(t *testing.T) {
			report, refused := ParseReport([]byte(body), testNow)
			assertNil(t, report)
			assertEqual(t, []Refusal{{Index: WholeReport, Field: "", Reason: ReasonJSON}}, refused)
		})
	}
}

func mustRefused(t *testing.T, report map[string]any) []Refusal {
	t.Helper()
	_, refused := ParseReport(mustJSON(t, report), testNow)
	return refused
}

// A report cannot grow past what one request should carry.
func TestParseReport_RefusesTooManyObservations(t *testing.T) {
	many := make([]map[string]any, MaxObservations+1)
	for i := range many {
		many[i] = goodObservation()
	}
	report, refused := ParseReport(reportBody(t, many...), testNow)
	assertNil(t, report)
	assertEqual(t, []Refusal{{Index: WholeReport, Field: "observations", Reason: ReasonTooMany}}, refused)
}

// Every kind of evidence, and every kind of fingerprint, gets through in the form a collector sends it.
func TestParseReport_AcceptsEveryKindOfEvidenceAndFingerprint(t *testing.T) {
	sha := strings.Repeat("9f", 32)
	evidence := []map[string]any{
		{"kind": "repo_file", "path": "src/agents/support.py", "start_line": 12, "sdk": "openai_agents", "language": "python", "contract_id": "ctr_1a2b3c4d", "commit": strings.Repeat("ab", 20)},
		{"kind": "file", "path": "~/.claude/settings.json", "sha256": sha},
		{"kind": "file", "path": "/opt/homebrew/bin/claude"},
		{"kind": "file", "path": "C:/Program Files/Cursor/Cursor.exe"},
		{"kind": "process", "process": "claude", "path": "/usr/local/bin/claude", "version": "2.1.0", "sha256": sha},
		{"kind": "installed_app", "app": "Grok", "version": "1.4", "publisher": "xAI", "path": "/Applications/Grok.app"},
		{"kind": "npm_package", "package": "@anthropic-ai/claude-code", "version": "2.1.0", "path": "/usr/local/lib/node_modules/@anthropic-ai/claude-code"},
		{"kind": "npm_package", "package": "opencode-ai", "path": "~/.local/share/pnpm/global/5/.pnpm/opencode-ai@1.0.0_" + strings.Repeat("a1", 16) + "/node_modules/opencode-ai"},
		{"kind": "python_package", "package": "hf_transfer", "version": "0.1.9"},
		{"kind": "ide_extension", "extension": "anthropic.claude-code", "publisher": "anthropic", "version": "2.1.0", "ide": "vscode"},
		{"kind": "browser_extension", "extension": "abcdefghijklmnopabcdefghijklmnop", "version": "1.0.0", "browser": "chrome"},
		{"kind": "network_connection", "host": "api.anthropic.com", "port": 443, "process": "claude"},
		{"kind": "oauth_grant", "provider": "okta", "client_id": "0oa19bntll839dKi6698", "scopes": []any{"okta.users.read", "https://www.googleapis.com/auth/gmail.readonly"}, "granted_at": "2026-10-01T00:00:00Z"},
		{"kind": "log_event", "provider": "okta", "event": "user.authentication.sso", "event_id": "7f3a9c1e-0000-4000-8000-000000000001", "at": "2026-11-08T12:00:00Z"},
		{"kind": "platform_record", "platform": "copilot-studio", "agent_id": "cr123_supportAgent", "environment": "Default-1234"},
		{"kind": "workload", "workload": "deployment/support-agent", "cluster": "prod-1", "namespace": "agents", "image": "registry.corp.test/agents/support@sha256:" + sha},
	}
	for _, e := range evidence {
		o := goodObservation()
		o["evidence"] = e
		report, refused := ParseReport(reportBody(t, o), testNow)
		requireEmpty(t, refused, "%v", e)
		requireLen(t, report.Observations, 1)
	}

	fingerprints := []string{
		"repo:github.com/acme/agents:src/agents/support.py#agt_1a2b3c4d",
		"repo:github.com/acme/agents:src/agents/support.py",
		"repo:gitlab.com/acme/platform/agents:agents/my agent.py",
		"repo:dev.azure.com/acme/core/_git/agents:a.py",
		"binary:sha256:" + sha,
		"image:sha256:" + sha,
		"process:claude",
		"process:gemini-cli",
		"platform:copilot-studio:cr123_supportAgent",
		"platform:bedrock:arn:aws:bedrock:us-east-1:123456789012:agent/ABCDEFGHIJ",
		"oauth:0oa19bntll839dKi6698:dana@corp.test",
		"oauth:123456-abc.apps.googleusercontent.com:dana@corp.test",
		"oauth:7f3a9c1e-0000-4000-8000-000000000001:dana@corp.test",
	}
	for _, fp := range fingerprints {
		o := goodObservation()
		o["fingerprint"] = fp
		report, refused := ParseReport(reportBody(t, o), testNow)
		requireEmpty(t, refused, fp)
		requireLen(t, report.Observations, 1)
	}
}

// A desktop app is a lead tied to a person: the person is required, and the
// observation is otherwise an ordinary one.
func TestParseReport_ALeadNamesAPerson(t *testing.T) {
	lead := goodObservation()
	lead["kind"] = KindLead
	lead["agent_type"] = "personal_agent"
	lead["layer"] = 4
	lead["fingerprint"] = "process:grok-desktop"
	lead["name"] = "Grok desktop app"
	lead["evidence"] = map[string]any{"kind": "installed_app", "app": "Grok", "version": "1.4"}

	report, refused := ParseReport(reportBody(t, lead), testNow)
	requireEmpty(t, refused)
	assertEqual(t, KindLead, report.Observations[0].Kind)

	delete(lead, "person")
	_, refused = ParseReport(reportBody(t, lead), testNow)
	assertEqual(t, []Refusal{{Index: 0, Field: "person", Reason: ReasonLeadPerson}}, refused)
}

// A report that speaks for one machine cannot carry another machine's
// sightings, or coverage would credit a machine that never reported.
func TestParseReport_AMachineReportsOnlyForItself(t *testing.T) {
	body := mustJSON(t, map[string]any{
		"schema_version": "1",
		"collector":      "endpoint-osquery",
		"reported_at":    "2026-11-09T02:15:00Z",
		"machine":        "lp-0143",
		"observations":   []any{goodObservation()},
	})
	report, refused := ParseReport(body, testNow)
	requireNotNil(t, report)
	assertEmpty(t, report.Observations)
	assertEqual(t, []Refusal{{Index: 0, Field: "source", Reason: ReasonNotTheReports}}, refused)
}

// The optional parts of a report come through as sent, and "not_covered"
// tells an empty list from none at all, which is how a collector clears it.
func TestParseReport_KeepsTheOptionalParts(t *testing.T) {
	r := map[string]any{
		"schema_version":    "1",
		"collector":         "github-org",
		"reported_at":       "2026-11-09T02:15:00Z",
		"machine":           "lp-0142",
		"interval_seconds":  3600,
		"expected_machines": []any{"lp-0142", "lp-0143"},
		"not_covered":       []any{"gitlab", "azure-devops"},
		"observations":      []any{},
	}
	report, refused := ParseReport(mustJSON(t, r), testNow)
	requireEmpty(t, refused)
	assertEqual(t, "lp-0142", report.Machine)
	assertEqual(t, 3600, report.IntervalSeconds)
	assertEqual(t, []string{"lp-0142", "lp-0143"}, report.ExpectedMachines)
	requireNotNil(t, report.NotCovered)
	assertEqual(t, []string{"azure-devops", "gitlab"}, *report.NotCovered, "a set, in order")

	r["not_covered"] = []any{}
	report, _ = ParseReport(mustJSON(t, r), testNow)
	requireNotNil(t, report.NotCovered)
	assertEmpty(t, *report.NotCovered)

	delete(r, "not_covered")
	report, _ = ParseReport(mustJSON(t, r), testNow)
	assertNil(t, report.NotCovered)
}

// The digest is what makes a repeat a repeat: it does not move with the time,
// the order of keys or white space, and it moves with anything else.
func TestContentDigest_IsTheObservationWithoutItsTime(t *testing.T) {
	parse := func(t *testing.T, raw []byte) Observation {
		t.Helper()
		report, refused := ParseReport(raw, testNow)
		requireEmpty(t, refused)
		return report.Observations[0]
	}
	base := parse(t, reportBody(t, goodObservation()))

	later := goodObservation()
	later["observed_at"] = "2026-11-09T02:50:00Z"
	assertEqual(t, base.ContentSHA256(), parse(t, reportBody(t, later)).ContentSHA256(), "a later sighting is the same observation")

	reordered := []byte(`{ "observations": [ {
		"person":"dana@corp.test","evidence":{"version":"2.1.0","package":"@anthropic-ai/claude-code","kind":"npm_package"},
		"confidence":90,"fingerprint":"process:claude","name":"Claude Code","agent_type":"coding_agent","layer":2,
		"observed_at":"2026-11-09T02:14:00Z","source":"device:lp-0142","collector":"endpoint-osquery","kind":"agent","schema_version":"1"
	} ], "reported_at":"2026-11-09T02:15:00Z", "collector":"endpoint-osquery", "schema_version":"1" }`)
	assertEqual(t, base.ContentSHA256(), parse(t, reordered).ContentSHA256(), "key order and white space are not content")

	for field, v := range map[string]any{
		"source":     "device:lp-0143",
		"confidence": 50,
		"person":     "sam@corp.test",
		"name":       "Claude",
		"evidence":   map[string]any{"kind": "npm_package", "package": "@anthropic-ai/claude-code", "version": "2.2.0"},
	} {
		changed := goodObservation()
		changed[field] = v
		assertNotEqual(t, base.ContentSHA256(), parse(t, reportBody(t, changed)).ContentSHA256(), field)
	}

	assertLen(t, base.ContentSHA256(), 64)
}

// The canonical form is what a test compares bytes against: keys in
// order, no white space, nothing escaped that need not be.
func TestCanonical_IsStableAndUnescaped(t *testing.T) {
	o := goodObservation()
	o["name"] = "R&D <agent>"[0:3] + " agent"
	report, refused := ParseReport(reportBody(t, o), testNow)
	requireEmpty(t, refused)
	got, err := report.Observations[0].Canonical()
	requireNoError(t, err)
	assertJSONEq(t, string(mustJSON(t, o)), string(got))
	assertContains(t, string(got), `"name":"R&D agent"`, "no HTML escapes")
	assertTrue(t, strings.HasPrefix(string(got), `{"agent_type":"coding_agent","collector":"endpoint-osquery","confidence":90,`), string(got))

	again, err := report.Observations[0].Canonical()
	requireNoError(t, err)
	assertEqual(t, got, again)
}

// What is derived from a fingerprint for the agent's row.
func TestParseFingerprint_NamesItsParts(t *testing.T) {
	fp, ok := ParseFingerprint("repo:github.com/acme/agents:src/a.py#agt_1a2b3c4d")
	requireTrue(t, ok)
	assertEqual(t, FingerprintRepo, fp.Kind)
	assertEqual(t, "github.com/acme/agents", fp.Repo)
	assertEqual(t, "src/a.py", fp.Path)
	assertEqual(t, "agt_1a2b3c4d", fp.Symbol)

	fp, ok = ParseFingerprint("platform:bedrock:arn:aws:bedrock:us-east-1:123456789012:agent/ABC")
	requireTrue(t, ok)
	assertEqual(t, FingerprintPlatform, fp.Kind)
	assertEqual(t, "bedrock", fp.Platform)
	assertEqual(t, "arn:aws:bedrock:us-east-1:123456789012:agent/ABC", fp.AgentID)

	fp, ok = ParseFingerprint("oauth:0oa19bntll839dKi6698:dana@corp.test")
	requireTrue(t, ok)
	assertEqual(t, FingerprintOAuth, fp.Kind)
	assertEqual(t, "0oa19bntll839dKi6698", fp.ClientID)
	assertEqual(t, "dana@corp.test", fp.User)

	fp, ok = ParseFingerprint("process:claude")
	requireTrue(t, ok)
	assertEqual(t, FingerprintProcess, fp.Kind)
	assertEqual(t, "claude", fp.Signature)

	_, ok = ParseFingerprint("repo:github.com/acme/agents:a#b/c.py")
	assertFalse(t, ok, "a # in a path could be read as the symbol")
}

// A machine's name comes out of its source the same way everywhere.
func TestMachineOf(t *testing.T) {
	assertEqual(t, "lp-0142", MachineOf("device:lp-0142"))
	assertEqual(t, "", MachineOf("repo:github.com/acme/agents"))
}

func TestValidAgentType(t *testing.T) {
	assertEqual(t, true, ValidAgentType("coding_agent"))
	assertEqual(t, false, ValidAgentType("Coding_Agent"))
	assertEqual(t, false, ValidAgentType(""))
}

func TestValidCollector(t *testing.T) {
	assertEqual(t, true, ValidCollector("discover"))
	assertEqual(t, true, ValidCollector("ci-nightly-2"))
	assertEqual(t, false, ValidCollector(""))
	assertEqual(t, false, ValidCollector("Discover"))
	assertEqual(t, false, ValidCollector("2-discover"))
	assertEqual(t, false, ValidCollector("discover_endpoint"))
	assertEqual(t, false, ValidCollector("d"+strings.Repeat("x", 63)))
}
