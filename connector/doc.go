// Package connector holds the interface every connector implements, the
// registry that lists them, the shared HTTP client and the two-phase runner.
//
// A connector only reads. Its requests follow no redirect, no response body
// and no credential ever reaches an error or a log line, and data that could
// not be read is named as a gap, so missing data never reads as clean.
package connector
