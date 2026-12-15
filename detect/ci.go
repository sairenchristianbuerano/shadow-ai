package detect

import "strings"

// ciNamed are the variables that name one CI system, in the order checked.
var ciNamed = []string{
	"GITHUB_ACTIONS", "GITLAB_CI", "TF_BUILD", "BITBUCKET_BUILD_NUMBER",
	"JENKINS_URL", "BUILDKITE", "CIRCLECI", "TEAMCITY_VERSION",
	"CODEBUILD_BUILD_ID", "TRAVIS", "APPVEYOR", "DRONE",
}

// CIVariable names the variable that shows the tool runs in CI, or returns
// "". A named system counts when its variable is not empty. The generic CI
// counts unless it is empty, false, 0 or no.
func CIVariable(getenv func(string) (string, bool)) string {
	if getenv == nil {
		return ""
	}
	for _, k := range ciNamed {
		if v, ok := getenv(k); ok && v != "" {
			return k
		}
	}
	if v, ok := getenv("CI"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "", "false", "0", "no":
		default:
			return "CI"
		}
	}
	return ""
}
