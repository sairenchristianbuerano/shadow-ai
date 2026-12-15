// Package repos scans the repos of an organization on a code host.
//
// It holds four connectors: GitHub, GitLab, AzureDevOps and Bitbucket (Bitbucket
// Cloud). All() returns them in id order. Each one makes a pass in this order:
// list the organization's repos, decide from each repo's file paths and
// manifests whether it may hold an agent, clone only the repos that may, hand
// each clone to the code scan, and delete the clone.
//
// The code scan is not part of this package. The caller gives each connector a
// ScanFunc, which takes a Target (the clone folder, the repo name and the
// signatures) and returns a Found (observations and the names of what it could
// not see). A caller wires it once, as an adapter over its own scan. A pass
// that needs more time than a runner's default should be given PassTimeout.
//
// ParseOrg reads the PROVIDER:NAME form of the --org flag and gives the
// connector id and the organization name.
//
// The safety rules:
//
//   - A credential is always needed. There is no anonymous mode.
//   - A pass only reads. It lists, reads manifests and clones.
//   - Missing data never drops a repo. A repo whose listing was cut short, or
//     whose manifest could not be read, is cloned.
//   - git runs with an allow-listed environment and every safety switch on its
//     command line: no hooks, no filters, no submodules, no symbolic links,
//     no redirects and no config file from the machine. The credential
//     reaches git only through its environment, never its arguments.
//   - A clone folder is private (mode 0700), holds one repo, and is deleted
//     after its scan, even when the scan fails, panics or runs out of time.
//   - Nothing from git, the host's answers or the credential reaches an error,
//     a log line, a gap or a problem. A failure becomes a short code.
//   - Requests are sent one at a time and wait for the host's rate limit.
package repos
