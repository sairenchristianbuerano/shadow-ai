package detect

import "testing"

func TestCIVariable(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"none", nil, ""},
		{"github", map[string]string{"GITHUB_ACTIONS": "true"}, "GITHUB_ACTIONS"},
		{"generic", map[string]string{"CI": "true"}, "CI"},
		{"false", map[string]string{"CI": "false"}, ""},
		{"zero", map[string]string{"CI": "0"}, ""},
		{"no", map[string]string{"CI": "no"}, ""},
		{"empty", map[string]string{"CI": ""}, ""},
		{"other word", map[string]string{"CI": "woodpecker"}, "CI"},
		{"named first", map[string]string{"GITLAB_CI": "true", "CI": "true"}, "GITLAB_CI"},
		{"named empty", map[string]string{"GITLAB_CI": ""}, ""},
		{"jenkins", map[string]string{"JENKINS_URL": "https://ci.corp.test"}, "JENKINS_URL"},
		{"order", map[string]string{"TRAVIS": "1", "BUILDKITE": "true"}, "BUILDKITE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CIVariable(func(k string) (string, bool) { v, ok := tt.vars[k]; return v, ok })
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
	if got := CIVariable(nil); got != "" {
		t.Errorf("nil getenv gave %q", got)
	}
}
