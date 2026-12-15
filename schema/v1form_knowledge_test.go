package schema

import "testing"

// A platform record that names no knowledge keeps none in the v1 form, where
// a null would be refused.
func TestV1Form_PlatformRecordWithoutKnowledge(t *testing.T) {
	r := inMemoryReport("",
		agentFor("platform:copilot-studio", "platform:copilot-studio:cr123_hrHelper", "", Evidence{"kind": "platform_record",
			"platform": "copilot-studio", "agent_id": "cr123_hrHelper"}),
	)
	out, refused := V1Form(r, testNow)
	requireEmpty(t, refused)
	requireLen(t, out.Observations, 1)
	if k, ok := out.Observations[0].Evidence["knowledge"]; ok {
		t.Fatalf("knowledge = %v, want no knowledge key", k)
	}
}
