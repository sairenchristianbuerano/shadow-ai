package schema

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// evidenceField is one field a kind of evidence allows.
type evidenceField struct {
	name     string
	required bool
	// check reads the field's value, and says why it is refused, or "".
	check func(raw json.RawMessage, now time.Time) (any, string)
	// highEntropy marks a field whose real values cannot be told from a
	// credential by looking random: a client id, a platform's id, a commit. Only a
	// credential's known marks refuse a value there. That is this schema's one
	// limit: a random string with no mark, put in such a field, is stored.
	highEntropy bool
}

// evidenceSchema is the allow list: every kind of evidence and every field each
// may hold. Evidence is one of four things, file, process, token and
// log line, so a reviewer can check why an agent was listed. Each kind here holds
// what shows that and nothing past it, which is what keeps this from being a place
// to put a file's contents:
//
//   - A file is its path and digest, never its bytes.
//   - A process is its name, path, version and digest, never its command line
//     or environment, which is where secrets are.
//   - A token (oauth_grant) is the client, the scopes and when, never its value.
//   - A log line (log_event) is the event's type and id, never the line, and the
//     id lets a reviewer find the line in the customer's own log.
//
// Adding a field here fails TestProjection_EveryFieldIsJustified until it says why
// the evidence line needs it. Adding a kind or a field is an addition to version 1:
// a Console older than the collector refuses it, loudly, until it is upgraded.
var evidenceSchema = map[string][]evidenceField{
	"repo_file": {
		{name: "path", required: true, check: stringField(checkRepoPath)},
		{name: "start_line", check: intField(1, 10_000_000)},
		{name: "sdk", check: stringField(checkToken)},
		{name: "language", check: stringField(checkToken)},
		{name: "contract_id", check: stringField(checkToken)},
		{name: "commit", check: stringField(checkCommit), highEntropy: true},
	},
	"file": {
		{name: "path", required: true, check: stringField(checkLocalPath)},
		{name: "sha256", check: stringField(checkSHA256), highEntropy: true},
	},
	"process": {
		{name: "process", required: true, check: stringField(checkToken)},
		{name: "path", check: stringField(checkLocalPath)},
		{name: "version", check: stringField(checkVersion)},
		{name: "sha256", check: stringField(checkSHA256), highEntropy: true},
	},
	"installed_app": {
		{name: "app", required: true, check: stringField(checkShortLabel)},
		{name: "version", check: stringField(checkVersion)},
		{name: "publisher", check: stringField(checkShortLabel)},
		{name: "path", check: stringField(checkLocalPath)},
	},
	"npm_package": {
		{name: "package", required: true, check: stringField(checkPackage)},
		{name: "version", check: stringField(checkVersion)},
		{name: "path", check: stringField(checkLocalPath)},
	},
	"python_package": {
		{name: "package", required: true, check: stringField(checkPackage)},
		{name: "version", check: stringField(checkVersion)},
		{name: "path", check: stringField(checkLocalPath)},
	},
	"ide_extension": {
		{name: "extension", required: true, check: stringField(checkToken)},
		{name: "publisher", check: stringField(checkToken)},
		{name: "version", check: stringField(checkVersion)},
		{name: "ide", check: stringField(checkToken)},
	},
	"browser_extension": {
		{name: "extension", required: true, check: stringField(checkToken)},
		{name: "version", check: stringField(checkVersion)},
		{name: "browser", check: stringField(checkToken)},
	},
	"network_connection": {
		{name: "host", required: true, check: stringField(checkHost)},
		{name: "port", check: intField(1, 65535)},
		{name: "process", check: stringField(checkToken)},
	},
	"oauth_grant": {
		{name: "provider", required: true, check: stringField(checkSlug)},
		{name: "client_id", required: true, check: stringField(checkClientID), highEntropy: true},
		{name: "scopes", check: scopesField},
		{name: "granted_at", check: timeField},
	},
	"log_event": {
		{name: "provider", required: true, check: stringField(checkSlug)},
		{name: "event", required: true, check: stringField(checkToken)},
		{name: "event_id", check: stringField(checkOpaque), highEntropy: true},
		{name: "at", check: timeField},
	},
	"platform_record": {
		{name: "platform", required: true, check: stringField(checkSlug)},
		{name: "agent_id", required: true, check: stringField(checkOpaque), highEntropy: true},
		{name: "environment", check: stringField(checkToken)},
		// What the platform says the agent is built to use: the tools its
		// planner can call, by the name the planner sees, the connectors those tools
		// reach, and its knowledge sources by kind and host. Never a tool's inputs, a
		// path, a query or a document: which SharePoint folder an agent reads names a
		// team, and what is in it is the customer's.
		{name: "tools", check: setField(maxPlatformItems, checkShortLabel)},
		{name: "connectors", check: setField(maxPlatformItems, checkToken)},
		{name: "knowledge", check: setField(maxPlatformItems, checkKnowledge)},
		// What Microsoft's agent registry and Entra Agent ID
		// say: the platform that built it, who published it, the channels it
		// reaches, its versions and status, its agent identity, that identity's
		// blueprint and state, and what a person tied to it is to it. Never its
		// description, instructions or conversation starters.
		{name: "built_with", check: stringField(checkSlug)},
		{name: "publishers", check: setField(maxPlatformItems, checkSlug)},
		{name: "channels", check: setField(maxPlatformItems, checkSlug)},
		{name: "versions", check: setField(maxPlatformItems, checkVersion)},
		{name: "status", check: stringField(checkSlug)},
		{name: "agent_identity", check: stringField(checkOpaque), highEntropy: true},
		{name: "blueprint", check: stringField(checkOpaque), highEntropy: true},
		{name: "identity_state", check: stringField(checkSlug)},
		{name: "person_roles", check: setField(maxPlatformItems, checkSlug)},
	},
	// An A2A Agent Card: what a host's card says its agent is, offers and
	// asks of a caller, all of it the card author's claim. Skills by name, endpoints
	// and auth by kind and host; never a URL's path, a key or an example input.
	"agent_card": {
		{name: "host", required: true, check: stringField(checkHost)},
		{name: "port", check: intField(1, 65535)},
		{name: "provider", check: stringField(checkShortLabel)},
		{name: "version", check: stringField(checkVersion)},
		{name: "skills", check: setField(maxPlatformItems, checkShortLabel)},
		{name: "endpoints", check: setField(20, checkToken)},
		{name: "auth", check: setField(20, checkSlug)},
		{name: "signature", required: true, check: stringField(checkOneOf("unsigned", "verified", "failed", "unverifiable"))},
		{name: "extended_card", check: boolField},
	},
	"workload": {
		{name: "workload", required: true, check: stringField(checkToken)},
		{name: "cluster", check: stringField(checkToken)},
		{name: "namespace", check: stringField(checkToken)},
		{name: "image", check: stringField(checkImage)},
		// The repo the image was built from, as host/path, from its labels
		// (org.opencontainers.image.source): what links a running image to the code
		// that made it. Never a URL, a branch or a commit.
		{name: "source", check: stringField(checkRepoName)},
	},
}

// parseEvidenceIn reads one evidence object, returning the field at fault and
// why, or an empty reason. Version 2 also knows the kinds of evidenceSchemaV2.
func parseEvidenceIn(raw json.RawMessage, now time.Time, v2 bool) (Evidence, string, string) {
	o, ok := decodeObject(raw)
	if !ok {
		return nil, "evidence", ReasonObject
	}
	kind, reason := o.readString("kind")
	if reason != "" {
		return nil, "evidence.kind", reason
	}
	fields, known := evidenceSchema[kind]
	if !known && v2 {
		fields, known = evidenceSchemaV2[kind]
	}
	if !known {
		return nil, "evidence.kind", ReasonUnknownValue
	}
	allowed := []string{"kind"}
	for _, f := range fields {
		allowed = append(allowed, f.name)
	}
	if name, found := unknownField(o, allowed); found {
		if name == "" {
			return nil, "evidence", ReasonNotInSchema
		}
		return nil, "evidence." + name, ReasonNotInSchema
	}
	values, field, why := readFields(o, fields, "evidence.", now)
	if why != "" {
		return nil, field, why
	}
	out := Evidence{"kind": kind}
	for name, v := range values {
		out[name] = v
	}
	return out, "", ""
}

// readFields reads the fields of a table from o, in table order, refusing the
// first that is missing when required or that its check refuses. prefix starts
// the refusal's field name.
func readFields(o object, fields []evidenceField, prefix string, now time.Time) (map[string]any, string, string) {
	out := map[string]any{}
	for _, f := range fields {
		value, present := o[f.name]
		if !present {
			if f.required {
				return nil, prefix + f.name, ReasonMissing
			}
			continue
		}
		v, why := f.check(value, now)
		if why != "" {
			return nil, prefix + f.name, why
		}
		out[f.name] = v
	}
	return out, "", ""
}

func stringField(check func(string) string) func(json.RawMessage, time.Time) (any, string) {
	return func(raw json.RawMessage, _ time.Time) (any, string) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil || isNull(raw) {
			return nil, ReasonString
		}
		if why := check(s); why != "" {
			return nil, why
		}
		return s, ""
	}
}

func intField(lowest, highest int) func(json.RawMessage, time.Time) (any, string) {
	return func(raw json.RawMessage, _ time.Time) (any, string) {
		n, why := wholeNumber(raw)
		if why != "" {
			return nil, why
		}
		if n < lowest || n > highest {
			return nil, ReasonShape
		}
		return n, ""
	}
}

func timeField(raw json.RawMessage, now time.Time) (any, string) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || isNull(raw) {
		return nil, ReasonString
	}
	if why := checkTime(s, now); why != "" {
		return nil, why
	}
	return s, ""
}

var (
	tokenShape   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._:/@+-]{0,127}$`)
	slugShape    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	versionShape = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_~-]{0,63}$`)
	packageShape = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9._-]{0,127}(/[A-Za-z0-9._-]{1,127})?$`)
	hostShape    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)
	ipv6Shape    = regexp.MustCompile(`^[0-9a-f:]*:[0-9a-f:]*$`)
	commitShape  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// imageShape is a reference: an optional registry host with a port, a path, a tag,
	// a digest.
	imageShape = regexp.MustCompile(`^([a-z0-9][a-z0-9.-]*(:[0-9]{1,5})/)?[a-z0-9][a-z0-9._/-]{0,255}(:[A-Za-z0-9._-]{1,128})?(@sha256:[0-9a-f]{64})?$`)
	scopeShape = regexp.MustCompile(`^([a-z]+://)?[A-Za-z0-9._:/-]{1,200}$`)
)

func checkToken(s string) string {
	if !tokenShape.MatchString(s) {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

func checkSlug(s string) string {
	if !slugShape.MatchString(s) {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

func checkVersion(s string) string {
	if !versionShape.MatchString(s) {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

func checkPackage(s string) string {
	if !packageShape.MatchString(s) {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

// checkHost takes a host name or an address, in lowercase. A URL has no business
// here: its path and query are what the person did.
func checkHost(s string) string {
	if len(s) > 253 || !(hostShape.MatchString(s) || ipv6Shape.MatchString(s)) {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

func checkSHA256(s string) string {
	if !sha256Shape.MatchString(s) {
		return ReasonShape
	}
	return ""
}

func checkCommit(s string) string {
	if !commitShape.MatchString(s) {
		return ReasonShape
	}
	return ""
}

// checkOpaque takes an id another system made, whose shape is that system's.
func checkOpaque(s string) string {
	if !opaqueShape.MatchString(s) {
		return ReasonShape
	}
	if credentialMark(s) {
		return ReasonCredential
	}
	return ""
}

func checkClientID(s string) string {
	if !clientIDShape.MatchString(s) {
		return ReasonShape
	}
	if credentialMark(s) {
		return ReasonCredential
	}
	return ""
}

// checkOneOf takes one of a fixed set of words.
func checkOneOf(words ...string) func(string) string {
	return func(s string) string {
		for _, w := range words {
			if s == w {
				return ""
			}
		}
		return ReasonUnknownValue
	}
}

// boolField takes true or false.
func boolField(raw json.RawMessage, _ time.Time) (any, string) {
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, ReasonShape
	}
	return b, ""
}

// checkRepoName takes a repo as host/path, the spelling a repo fingerprint uses.
func checkRepoName(s string) string {
	if _, ok := RepoName(s); !ok || s != strings.ToLower(s) {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

func checkImage(s string) string {
	if !imageShape.MatchString(s) {
		return ReasonShape
	}
	name, _, _ := strings.Cut(s, "@")
	if looksSecret(name) {
		return ReasonCredential
	}
	return ""
}

// maxPlatformItems bounds each list on a platform record. Microsoft's inventory
// returns at most 200 resources of a type for one agent, which is the most any
// platform here lists.
const maxPlatformItems = 200

// setField reads a list of strings, each of which check takes, as a set in order,
// so a platform that lists them differently from one read to the next is not a new
// observation each time.
func setField(most int, check func(string) string) func(json.RawMessage, time.Time) (any, string) {
	return func(raw json.RawMessage, _ time.Time) (any, string) {
		list, ok := readStrings(raw)
		if !ok {
			return nil, ReasonList
		}
		if len(list) > most {
			return nil, ReasonTooMany
		}
		for _, s := range list {
			if why := check(s); why != "" {
				return nil, why
			}
		}
		return sortedSet(list), ""
	}
}

var knowledgeKindShape = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// checkKnowledge takes a knowledge source as its kind, with the host it reads from
// when it has one: sharepoint:contoso.sharepoint.com, public-site:docs.corp.test,
// files. Never a path or a site's address, which names a team or a document.
func checkKnowledge(s string) string {
	kind, host, hasHost := strings.Cut(s, ":")
	if !knowledgeKindShape.MatchString(kind) {
		return ReasonShape
	}
	if looksSecret(kind) {
		return ReasonCredential
	}
	if hasHost {
		return checkHost(host)
	}
	return ""
}

// scopesField reads a grant's scopes: a set, in order, so a provider that lists
// them differently from one poll to the next is not a new observation each time.
func scopesField(raw json.RawMessage, _ time.Time) (any, string) {
	list, ok := readStrings(raw)
	if !ok {
		return nil, ReasonList
	}
	if len(list) > maxScopes {
		return nil, ReasonTooMany
	}
	for _, s := range list {
		if why := checkScope(s); why != "" {
			return nil, why
		}
	}
	return sortedSet(list), ""
}

// checkScope takes one scope of a grant.
func checkScope(s string) string {
	if !scopeShape.MatchString(s) {
		return ReasonShape
	}
	// A scope may be a URL, and that is the one place one is allowed.
	bare := s
	if i := strings.Index(s, "://"); i >= 0 {
		bare = s[i+3:]
	}
	if looksSecret(bare) {
		return ReasonCredential
	}
	return ""
}

// checkShortLabel takes a short name a vendor chose.
func checkShortLabel(s string) string {
	return checkLabel(s, 128)
}

// checkLabel takes a name a person chose: words, not a document. It is the one
// free-text shape in the schema, so what it refuses matters: line breaks, and the
// punctuation of JSON, a command line and an assignment, which is how file
// contents and secrets look when they land in a name.
func checkLabel(s string, max int) string {
	if s == "" {
		return ReasonShape
	}
	if len(s) > max {
		return ReasonTooLong
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			continue
		}
		if !strings.ContainsRune(" ._-+()&'/:,#@!", r) {
			return ReasonShape
		}
	}
	if strings.TrimSpace(s) != s {
		return ReasonShape
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

// pathRune is what a path may hold, on top of letters and digits. A # would read
// as a fingerprint's symbol, and ?, = and & are how a query gets into a path.
func pathRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || strings.ContainsRune("._-+@()[] /~,", r)
}

// segmentsClimb reports whether a path has an empty, . or .. segment.
func segmentsClimb(path string) bool {
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// checkRepoPath takes a file's path inside a repo, as a receiver does:
// relative, with forward slashes, never climbing out.
func checkRepoPath(s string) string {
	if s == "" || len(s) > maxPathLen || strings.HasPrefix(s, "/") || segmentsClimb(s) {
		return ReasonRepoPath
	}
	for _, r := range s {
		if !pathRune(r) {
			return ReasonRepoPath
		}
	}
	if looksSecret(s) {
		return ReasonCredential
	}
	return ""
}

var (
	windowsRoot = regexp.MustCompile(`^[A-Za-z]:/`)
	// A home directory written out names the person on every line of every
	// machine, which the person field already does once, and makes the same
	// file a different path on each machine. Any path through a directory called
	// Users or home counts, in any case, because they turn up behind other mounts
	// (/mnt/c/Users, /Volumes/Data/Users, /var/home).
	homeDirectory = regexp.MustCompile(`(?i)(^|/)(users|home)/[^/]+|^/root(/|$)`)
)

// checkLocalPath takes a path on a machine. It is absolute, or starts from ~/,
// and a home directory must be written as ~/: the collector knows it and the
// reviewer does not need it. Project names under ~/ stay, because which project
// holds a config file is what makes the evidence checkable.
func checkLocalPath(s string) string {
	if s == "" || len(s) > maxPathLen || strings.Contains(s, `\`) {
		return ReasonPath
	}
	if !strings.HasPrefix(s, "~/") && homeDirectory.MatchString(s) {
		return ReasonHomePath
	}
	var rest string
	switch {
	case strings.HasPrefix(s, "~/"):
		rest = s[2:]
	case strings.HasPrefix(s, "/"):
		rest = s[1:]
	case windowsRoot.MatchString(s):
		rest = s[3:]
	default:
		return ReasonPath
	}
	if segmentsClimb(rest) {
		return ReasonPath
	}
	for _, r := range rest {
		if !pathRune(r) {
			return ReasonPath
		}
	}
	if pathLooksSecret(s) {
		return ReasonCredential
	}
	return ""
}
