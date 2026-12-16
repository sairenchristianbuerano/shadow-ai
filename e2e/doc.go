// Package e2e holds the tests that run Trustabl Discover's parts together: one
// run over a stand-in organization in which every connector reads its fake,
// the cases in which a source could not be read and the report must say so,
// and a measurement of a large synthetic run.
//
// The discovery run is not a command in this build yet, so the tests put one
// together from the packages that command will call (see run_test.go). Nothing
// here reaches the network: every fake listens on the local machine only.
package e2e
