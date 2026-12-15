// Package endpoint scans one machine for AI agents without installing
// anything.
//
// Every operating system call (registry, process list, firmware table,
// elevation) sits behind the Env struct, and every file read goes through the
// safefs package, which maps a machine path such as /etc/os-release or
// C:/Users/dana under a root folder. So the readers are the same on every
// operating system and run against the fixture trees in testdata/ on any of
// them.
//
// Scan runs the readers and returns a Result: findings (agents and leads),
// parts (settings, hooks, skills, subagents, plugins), controls, MCP servers
// and the gaps it could not cover. BuildReport turns a Result into one schema
// version 2 report, with an owner claim for each observation. Where a thing is
// kept, and what counts as an agent, comes from the signatures bundle and
// never from Go code.
//
// A reader keeps names and declared settings only. It never keeps the content
// of a file, a skill's or subagent's text, a hook's command line, a process's
// command line or environment, or an MCP server's environment, headers or
// arguments other than the launched package.
package endpoint
