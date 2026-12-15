package yamlite

import (
	"testing"
	"time"
)

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		agentYAML, connectorToolYAML, mcpToolYAML, flowToolYAML,
		sharePointYAML, publicSiteYAML, topicYAML, kubeconfigYAML, gkeKubeconfigYAML,
		"a: one\n  two\n\n  three\nb: \"x\n  y\"\n",
		"kind: [not, yaml",
		"a: [1, {b: c}]\n",
		"a: |\n  x\n",
		"- - a\n  - b\n",
		`{"a": [1, "b"]}`,
		"a: &x 1\nb: *x\n",
		"a:\n\tb: 1\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		start := time.Now()
		_, _ = Parse(data)
		if d := time.Since(start); d > time.Second {
			t.Fatalf("Parse took %v for %d bytes", d, len(data))
		}
	})
}
