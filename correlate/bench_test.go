package correlate

import (
	"fmt"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// BenchmarkRunLargeTenant runs a tenant with 20,000 installs on distinct
// machines and 4,000 code rows, each with a runtime that shares its image.
func BenchmarkRunLargeTenant(b *testing.B) {
	bundle, err := signatures.Embedded()
	if err != nil {
		b.Fatal(err)
	}
	var inputs []Input
	for n := range 20000 {
		inputs = append(inputs, installOn("endpoint", fmt.Sprintf("dev-%05d", n), "claude-code", serialKey(fmt.Sprintf("SER%06d", n))))
	}
	for n := range 4000 {
		image := fmt.Sprintf("image:sha256:%064x", n)
		code := edit(codeRow("dana@corp.test", image), func(o *schema.Observation) {
			o.Fingerprint = fmt.Sprintf("repo:github.com/acme/agents:src/agent.py#a%d", n)
		})
		inputs = append(inputs, code, workload(image, fmt.Sprintf("resource:acme:wf-%d", n)))
	}
	b.ResetTimer()
	for range b.N {
		if _, err := Run(inputs, Options{At: testAt, Bundle: bundle}); err != nil {
			b.Fatal(err)
		}
	}
}
