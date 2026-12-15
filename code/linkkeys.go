package code

import (
	"regexp"
	"sort"

	"github.com/trustabl/shadow-ai/schema"
)

var (
	imageDigest = regexp.MustCompile(`@sha256:([0-9a-f]{64})`)
	awsARN      = regexp.MustCompile(`arn:aws[a-z-]*:(?:bedrock|bedrock-agentcore):[a-z0-9-]*:[0-9]{12}:[A-Za-z0-9_+=,.@:/-]+`)
)

// linkKeys returns the sorted set of Bedrock or AgentCore ARN keys named in
// data, and image digest keys too when images is true. Only keys the schema
// accepts are kept.
func linkKeys(data []byte, images bool) []string {
	set := map[string]bool{}
	if images {
		for _, m := range imageDigest.FindAllSubmatch(data, -1) {
			set["image:sha256:"+string(m[1])] = true
		}
	}
	for _, m := range awsARN.FindAll(data, -1) {
		s := string(m)
		for len(s) > 0 && (s[len(s)-1] == '.' || s[len(s)-1] == ',' || s[len(s)-1] == ':') {
			s = s[:len(s)-1]
		}
		set[s] = true
	}
	var out []string
	for k := range set {
		if form, ok := schema.ParseKey(k); ok && (form == schema.KeyImage || form == schema.KeyARN) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
