package entratest

import "embed"

// Golden holds the golden sets: Microsoft's answers for the demo tenant,
// recorded from the stand-in, and the output a pass must make of them. Another
// copy of this connector passes a set when, run against its recording, it
// returns the set's agent observations (compared without connector, role and
// keys) and the set's gap names. demo.json is the Entra connector's, and
// m365.json the Microsoft 365 connector's.
//
//go:embed testdata/golden
var Golden embed.FS
