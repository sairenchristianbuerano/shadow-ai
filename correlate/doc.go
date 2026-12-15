// Package correlate turns the observations of one run into one record per
// agent instance. Devices are resolved first, with guards that keep a bad key
// (a junk serial, a key shared by too many machines, a key that would join two
// different machines) from merging records that are not the same thing. A
// refused key still links records and is reported as a gap.
package correlate
