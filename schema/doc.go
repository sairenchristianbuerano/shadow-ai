// Package schema is the report schema: the types a collector sends, their
// parsing and validation, canonical JSON, and fingerprints. Collectors write
// observations in one schema, and a receiver dedupes them into agents by
// fingerprint. The package uses the standard library only, so a collector in
// another repo can test against the golden sets in testdata.
//
// The schema is a privacy boundary as much as a format. An observation can name
// a person, a device and a path, so every field and every kind of evidence is
// on an allow list, and anything else is refused rather than dropped: a
// collector that sends a file's contents is misconfigured and should hear about
// it. A receiver never rewrites a value it was sent, except to put a set in
// order; a value in the wrong form is refused, so what is stored is what was
// sent, and two collectors that pass agree on the same bytes.
package schema
