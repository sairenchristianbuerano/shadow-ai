// Package signatures holds the signatures bundle: the one data file that says
// what Trustabl Discover recognizes. It reads the bundle strictly, checks a
// newer bundle against its published checksum, and says how old the data is.
// It never touches the network.
package signatures
