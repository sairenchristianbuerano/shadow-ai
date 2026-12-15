// Package connectortest holds what a connector's tests need: a fake
// connector, a fake machine, a replay server that stands in for a vendor's
// API, and a check that an output is one the report accepts.
//
// Nothing here reaches the network. The replay server listens on the local
// machine only, and it answers from a recording kept in the test's data.
package connectortest
