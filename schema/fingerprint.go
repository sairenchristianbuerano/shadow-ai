package schema

import (
	"regexp"
	"strings"
)

// The kinds of fingerprint, one for each way an agent is matched across reports.
const (
	FingerprintRepo     = "repo"
	FingerprintBinary   = "binary"
	FingerprintImage    = "image"
	FingerprintProcess  = "process"
	FingerprintPlatform = "platform"
	FingerprintOAuth    = "oauth"
)

// maxRepoLen is the longest a repo's name may be: it goes in a column of its own.
const maxRepoLen = 255

// Fingerprint is a fingerprint's parts. Only those of its Kind are set.
type Fingerprint struct {
	Kind string
	// Repo, Path and Symbol are a repo kind's: lowercase host and path of the
	// repo, the file relative to it, and which agent in the file. One file often
	// declares several agents, so a scanner names each with Symbol, for instance
	// an agent id the scanner holds, which does not move with the line.
	Repo, Path, Symbol string
	// SHA256 is a binary or image kind's digest, in lowercase hex.
	SHA256 string
	// Signature is a process kind's name from a collector's signature list.
	Signature string
	// Platform and AgentID are a platform kind's.
	Platform, AgentID string
	// ClientID and User are an oauth kind's. User is an address.
	ClientID, User string
}

var (
	repoShape      = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(/[a-z0-9._-]+){2,}$`)
	symbolShape    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	sha256Shape    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	signatureShape = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	platformShape  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	opaqueShape    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._:/@-]{0,254}$`)
	clientIDShape  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]{0,254}$`)
)

// ParseFingerprint reads a fingerprint, the key an agent is deduped by. An agent
// seen by two collectors is one record exactly when they send the same string,
// so there is one spelling of each and any other is refused, never normalized:
//
//	repo:<host>/<path of the repo>:<file relative to the repo>[#<symbol>]
//	binary:sha256:<digest>      one build of a binary with no signature to name it
//	image:sha256:<digest>       a container image
//	process:<signature>         a known tool, by its name in a signature list
//	platform:<platform>:<id>    a builder platform's agent
//	oauth:<client id>:<user>    a personal agent, by the grant and whose it is
//
// A process signature names the tool, not a build, so an upgrade is not a new
// agent; the version goes in the evidence. A digest does change with an upgrade,
// so a known tool should not be fingerprinted by one. None of the forms but oauth
// names a machine or a person, so one tool on a hundred machines is one agent with
// a hundred sightings, and which machines is on its observations.
func ParseFingerprint(s string) (Fingerprint, bool) {
	if len(s) > maxFingerprintLen {
		return Fingerprint{}, false
	}
	kind, rest, ok := strings.Cut(s, ":")
	if !ok {
		return Fingerprint{}, false
	}
	switch kind {
	case FingerprintRepo:
		repo, path, ok := strings.Cut(rest, ":")
		if !ok || len(repo) > maxRepoLen || !repoShape.MatchString(repo) || strings.HasSuffix(repo, ".git") {
			return Fingerprint{}, false
		}
		var symbol string
		if p, sym, hasSymbol := strings.Cut(path, "#"); hasSymbol {
			if !symbolShape.MatchString(sym) || looksSecret(sym) {
				return Fingerprint{}, false
			}
			path, symbol = p, sym
		}
		if checkRepoPath(path) != "" {
			return Fingerprint{}, false
		}
		return Fingerprint{Kind: kind, Repo: repo, Path: path, Symbol: symbol}, true
	case FingerprintBinary, FingerprintImage:
		digest, ok := strings.CutPrefix(rest, "sha256:")
		if !ok || !sha256Shape.MatchString(digest) {
			return Fingerprint{}, false
		}
		return Fingerprint{Kind: kind, SHA256: digest}, true
	case FingerprintProcess:
		if !signatureShape.MatchString(rest) || looksSecret(rest) {
			return Fingerprint{}, false
		}
		return Fingerprint{Kind: kind, Signature: rest}, true
	case FingerprintPlatform:
		platform, id, ok := strings.Cut(rest, ":")
		if !ok || !platformShape.MatchString(platform) || !opaqueShape.MatchString(id) || credentialMark(id) {
			return Fingerprint{}, false
		}
		return Fingerprint{Kind: kind, Platform: platform, AgentID: id}, true
	case FingerprintOAuth:
		// An address has no colon, so the last one ends the client id.
		i := strings.LastIndex(rest, ":")
		if i < 0 {
			return Fingerprint{}, false
		}
		client, user := rest[:i], rest[i+1:]
		if !clientIDShape.MatchString(client) || credentialMark(client) || len(user) > 320 || !addressShape.MatchString(user) {
			return Fingerprint{}, false
		}
		return Fingerprint{Kind: kind, ClientID: client, User: user}, true
	}
	return Fingerprint{}, false
}
