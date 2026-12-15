package code

import (
	"context"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestPrivacy_PlantedAnalyzerOutputNeverReachesTheReport(t *testing.T) {
	repo := scanFixture(t)
	exe := fakeAnalyzer(t, map[string]string{"CODE_FAKE_STDOUT_FILE": fixtureJSONPath(t)})
	res, err := Scan(context.Background(), scanOpts(t, exe, RepoInput{Path: repo, Local: true}))
	if err != nil {
		t.Fatal(err)
	}
	r, err := BuildReport(res, reportMeta)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := r.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"PLANTED", "rm -rf", "evil.test", "curl", "npx", "--no-preserve-root", "git diff"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("report holds %q", s)
		}
	}
	for _, p := range byKind(r, schema.KindPart) {
		if tools, ok := p.Attributes["tools"].([]string); ok {
			for _, tl := range tools {
				if strings.Contains(tl, "(") {
					t.Errorf("part tool %q", tl)
				}
			}
		}
	}
}
