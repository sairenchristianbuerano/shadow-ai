// Package run is the engine of one discovery run: it reads the connected
// connectors in both phases, scans this machine and the local repos,
// correlates every observation into agents, scores them and finishes the
// report. It writes and pushes nothing; the command line does that.
package run
