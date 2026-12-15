// Package risk works out, for one agent, a score from 0 to 100 with every
// factor's points, its band, the strongest control in force and the stage that
// control gives, how ready the agent is to run in isolation, and the next step.
//
// It reads no file, makes no network call and keeps no state. The caller gives
// the facts and the time the run started.
//
// Missing data never reads as clean. A danger that no source could check adds
// nothing, is named in NotChecked, and leaves the score a floor ("at least
// N"). Missing governance (no known owner or control) counts against the agent
// whether or not anything could look.
//
// A Console that scores agents with its own code can give a different score
// for the same agent until it uses this package.
package risk
