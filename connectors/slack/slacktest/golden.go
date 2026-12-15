package slacktest

import "embed"

// Golden holds the golden sets: Slack's answers for the demo organization,
// recorded from the stand-in, and the output a pass must make of them. Another
// copy of this connector passes a set when, run against its recording, it
// returns the set's agent observations (compared without connector, role and
// keys) and the set's gap names.
//
//go:embed testdata/golden
var Golden embed.FS
