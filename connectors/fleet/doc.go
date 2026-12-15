// Package fleet reads a Fleet server's hosts and the software on them, and
// turns each host into a device observation and an agent observation for each
// installed product the signatures bundle knows.
//
// It sends two calls, both GET: the host list at /api/v1/fleet/hosts with its
// software inventory, and /api/v1/fleet/me to check a token found on disk. The
// token belongs to an API-only user with the Observer role, global or on a
// team, so it can read and nothing more. It never runs a live query.
//
// Fleet's inventory holds installed software only. It cannot see the parts of
// an agent (skills, hooks), MCP configs or running processes, so those are
// known gaps, and a host with no software rows is a gap of its own.
//
// A host is named by its hostname, else its computer name, lower-cased and
// cleaned until the report takes it (device-name). A host with no usable name
// is skipped and counted as unattributed. A host carries every key Fleet knows
// for it: the name, the serial and the hardware UUID as hashes, never raw, and
// Fleet's own host id. A serial or UUID that is empty, a known placeholder or
// all F is left out, so two machines never meet through a value they share.
//
// Detect reads fleetctl's config file (~/.fleet/config), context default, for a
// Fleet address and API token, and checks the token with /api/v1/fleet/me. The
// rootca and tls-skip-verify settings are not used, and certificate checks are
// never skipped.
//
// The connector is untested until it has run against a self-hosted Fleet.
package fleet
