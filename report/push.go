package report

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// PushPath is the route a Trustabl Console takes a collector's report on.
const PushPath = "/api/collect/inventory/observations"

// TokenVariable names the environment variable that holds the collector token
// a push sends.
const TokenVariable = "TRUSTABL_COLLECTOR_TOKEN"

// The most one part of a push holds: a Console reads at most this many
// observations, and this many bytes, in one request.
const (
	MaxPartObservations = schema.MaxObservations
	MaxPartBytes        = 2 << 20
)

const (
	// pushTries is how often a part is sent before the push gives up.
	pushTries = 5
	// pushTryTimeout bounds one try.
	pushTryTimeout = 60 * time.Second
	// minRetryWait and maxRetryWait hold a Retry-After header in bounds.
	minRetryWait = time.Second
	maxRetryWait = 60 * time.Second
	// maxAnswer is the most of the Console's answer that is read.
	maxAnswer = 1 << 20
	// unknownIndex is the Index of a refusal the Console gave for an index
	// outside the part it answered.
	unknownIndex = -2
)

// PushURL turns a Console's address into the URL a push posts to. The address
// is https, or plain http to this machine (localhost, 127.0.0.1 or ::1), with
// no user name, password, query or fragment. The route is added unless the
// path already ends with it. An error never repeats the address, which may
// hold a secret.
func PushURL(address string) (string, error) {
	const example = "such as https://console.example.com"
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Opaque != "" || u.Hostname() == "" {
		return "", fmt.Errorf("the Console address must be a URL, %s", example)
	}
	if u.User != nil {
		return "", errors.New("the Console address must not hold a user name or password")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return "", errors.New("the Console address must not hold a query or a fragment")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return "", errors.New("the Console address must use https; plain http goes only to this machine")
		}
	default:
		return "", fmt.Errorf("the Console address must be an https URL, %s", example)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	path := strings.TrimSuffix(u.Path, "/")
	if !strings.HasSuffix(path, PushPath) {
		path += PushPath
	}
	u.Path, u.RawPath = path, ""
	return u.String(), nil
}

// loopback reports whether host is this machine.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// CheckToken trims the collector token and checks that it can be one:
// printable ASCII with no space. An error names the variable and never the
// token.
func CheckToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", fmt.Errorf("%s is not set; a push sends the collector token the Console's operator made", TokenVariable)
	}
	for i := 0; i < len(token); i++ {
		if c := token[i]; c <= ' ' || c > '~' {
			return "", fmt.Errorf("%s holds a space or a character no token holds", TokenVariable)
		}
	}
	return token, nil
}

// PushOptions says where and how a report is pushed.
type PushOptions struct {
	// URL is where to post, from PushURL.
	URL string
	// Token is the collector token, from CheckToken.
	Token string
	// Collector, when set, is the collector name to send under, in place of
	// the report's.
	Collector string
	// MachineGaps, when not nil, is the not_covered list sent for a report
	// that speaks for one machine, in place of the report's own. Every machine
	// then sends the same list, so the one coverage row a Console keeps per
	// collector does not change from machine to machine. The report's
	// signatures_stale is kept.
	MachineGaps []string
	// UserAgent is sent as the User-Agent header. Empty is trustabl-discover.
	UserAgent string
	// Now is the clock the version 1 form is checked against. Zero is now.
	Now time.Time
	// Sleep waits between tries. Nil waits on the clock.
	Sleep func(ctx context.Context, d time.Duration) error
}

// PushResult is what a push did. A refusal's Index points into the
// observations of the report given to Push. It is schema.WholeReport for a
// report field, and -2 when the Console named an observation outside the part
// it answered.
type PushResult struct {
	// Parts is how many parts the Console took.
	Parts int
	// Accepted is how many observations the Console took.
	Accepted int
	// LeftOut is what the version 1 form cannot hold, so it was not sent.
	LeftOut []schema.Refusal
	// Refused is what the Console refused.
	Refused []schema.Refusal
	// Agents is how many agents the observations the Console took make, and
	// Unowned how many of them have no owner. Both are counted only when the
	// push succeeds.
	Agents, Unowned int
}

// PushError is a push that failed. Its message names no token, no value of
// the report and nothing of the Console's answer but a refusal's field and
// reason.
type PushError struct {
	// Status is the Console's last answer, 0 when none came.
	Status int
	// Part is the part that failed, from 1, of Parts. Part is 0 when the
	// Console refused every part, and both are 0 when nothing was sent.
	Part, Parts int
	// Tries is how often the failed part was sent.
	Tries int
	msg   string
}

func (e *PushError) Error() string { return e.msg }

// which names what failed: the report, or one part of it.
func (e *PushError) which() string {
	if e.Parts <= 1 {
		return "the report"
	}
	return fmt.Sprintf("part %d of %d", e.Part, e.Parts)
}

// Push sends r to a Console in the version 1 form, in parts of at most
// MaxPartObservations observations and MaxPartBytes bytes, each with the
// report's fields. It tries a part again on 429, 502, 503, 504 or a failed
// connection, up to 5 tries, waiting 1, 2, 4 and 8 seconds or what
// Retry-After asks. It stops at the first part that fails: the Console keeps
// the parts before it, and sending the report again is safe, because the
// Console counts a repeat as a duplicate. It follows no redirect, and it
// never changes r.
//
// Push sends nothing when the version 1 form leaves out every agent and lead
// r holds: an empty report would read as a machine with nothing on it. The
// result is filled as far as the push went. An error is a *PushError.
func Push(ctx context.Context, r *schema.Report, o PushOptions) (PushResult, error) {
	if r == nil {
		return PushResult{}, &PushError{msg: "there is no report to push"}
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	form, leftOut := schema.V1Form(pushSource(r, o), now)
	res := PushResult{LeftOut: leftOut}
	if form == nil {
		msg := "the report has no version 1 form"
		if len(leftOut) > 0 {
			msg += " (" + safeText(leftOut[0].Text()) + ")"
		}
		res.LeftOut = nil
		return res, &PushError{msg: msg + "; nothing was sent"}
	}
	index, ok := formIndex(r, leftOut, len(form.Observations))
	if !ok {
		return res, &PushError{msg: "the version 1 form does not line up with the report; nothing was sent"}
	}
	if len(form.Observations) == 0 && slices.ContainsFunc(leftOut, func(rf schema.Refusal) bool { return rf.Index >= 0 }) {
		return res, &PushError{msg: "nothing was sent: the version 1 form left out every agent and lead, " +
			"and an empty report would read as a machine with nothing on it"}
	}
	parts, err := split(form, MaxPartObservations, MaxPartBytes)
	if err != nil {
		return res, &PushError{msg: err.Error() + "; nothing was sent"}
	}

	p := newPusher(o)
	defer p.client.CloseIdleConnections()
	var accepted []int // indexes into form.Observations
	for k, part := range parts {
		ans, err := p.send(ctx, part.body, k+1, len(parts))
		res.Refused = append(res.Refused, mapRefusals(ans.Refused, part, index)...)
		if errors.Is(err, errPartRefused) {
			// Nothing of this part was kept, and its refusals say why. The
			// other parts still go, as they would in one request.
			continue
		}
		if err != nil {
			var pe *PushError
			if errors.As(err, &pe) && res.Parts > 0 {
				pe.msg += fmt.Sprintf("; the Console took %d of %d parts, and sending the report again is safe", res.Parts, len(parts))
			}
			return res, err
		}
		res.Parts++
		refused := map[int]bool{}
		for _, rf := range ans.Refused {
			refused[rf.Index] = true
		}
		for j, fi := range part.obs {
			if !refused[j] {
				accepted = append(accepted, fi)
			}
		}
	}
	if res.Parts == 0 {
		return res, &PushError{Status: http.StatusBadRequest, Parts: len(parts),
			msg: "the Console refused every observation in the report (400)"}
	}
	res.Accepted = len(accepted)
	res.Agents, res.Unowned = countAgents(r, form, index, accepted)
	return res, nil
}

// pushSource is r as it is sent: under o.Collector when set, and with the
// machine gaps when r speaks for one machine. It shares what it does not
// change with r.
func pushSource(r *schema.Report, o PushOptions) *schema.Report {
	src := *r
	if o.Collector != "" {
		src.Collector = o.Collector
		src.Observations = make([]schema.Observation, len(r.Observations))
		for i, obs := range r.Observations {
			obs.Collector = o.Collector
			src.Observations[i] = obs
		}
	}
	if o.MachineGaps != nil && r.Machine != "" {
		gaps := slices.Clone(o.MachineGaps)
		if r.NotCovered != nil && slices.Contains(*r.NotCovered, schema.GapSignaturesStale) {
			gaps = append(gaps, schema.GapSignaturesStale)
		}
		slices.Sort(gaps)
		gaps = slices.Compact(gaps)
		src.NotCovered = &gaps
	}
	return &src
}

// formIndex maps each observation of the version 1 form to its index in
// r.Observations. V1Form keeps the agents and leads in order and gives each
// one it leaves out a refusal with its index; it reports false when the
// count does not match.
func formIndex(r *schema.Report, leftOut []schema.Refusal, n int) ([]int, bool) {
	out := map[int]bool{}
	for _, rf := range leftOut {
		if rf.Index >= 0 {
			out[rf.Index] = true
		}
	}
	index := make([]int, 0, n)
	for i, obs := range r.Observations {
		if (obs.Kind == schema.KindAgent || obs.Kind == schema.KindLead) && !out[i] {
			index = append(index, i)
		}
	}
	return index, len(index) == n
}

// pushPart is one request of a push: the indexes of the form's observations
// it holds, and its body.
type pushPart struct {
	obs  []int
	body []byte
}

// split packs the form's observations into parts, in order, each holding as
// many as fit in maxObs observations and maxBytes bytes with the report's
// fields. A body is the part's canonical form. A form with no observations is
// one part with none.
func split(form *schema.Report, maxObs, maxBytes int) ([]pushPart, error) {
	empty, err := encodePart(form, nil)
	if err != nil {
		return nil, err
	}
	sizes := make([]int, len(form.Observations))
	for i, obs := range form.Observations {
		b, err := obs.Canonical()
		if err != nil {
			return nil, err
		}
		sizes[i] = len(b)
	}
	var parts []pushPart
	var cur []int
	size := len(empty)
	flush := func() error {
		body, err := encodePart(form, cur)
		if err != nil {
			return err
		}
		if len(body) > maxBytes {
			return errors.New("a part came out larger than a Console takes")
		}
		parts = append(parts, pushPart{obs: cur, body: body})
		cur, size = nil, len(empty)
		return nil
	}
	for i, n := range sizes {
		if len(cur) > 0 && (len(cur) == maxObs || size+1+n > maxBytes) {
			if err := flush(); err != nil {
				return nil, err
			}
		}
		add := n
		if len(cur) > 0 {
			add++ // the comma before it
		}
		if size+add > maxBytes {
			return nil, errors.New("an observation is too large to send in one part")
		}
		cur = append(cur, i)
		size += add
	}
	if len(cur) > 0 || len(parts) == 0 {
		if err := flush(); err != nil {
			return nil, err
		}
	}
	return parts, nil
}

// encodePart is the canonical form of the report's fields with the
// observations at idx.
func encodePart(form *schema.Report, idx []int) ([]byte, error) {
	p := *form
	p.Observations = make([]schema.Observation, 0, len(idx))
	for _, i := range idx {
		p.Observations = append(p.Observations, form.Observations[i])
	}
	return p.Canonical()
}

// mapRefusals points the Console's refusals for a part at the observations
// of the report.
func mapRefusals(refused []schema.Refusal, part pushPart, index []int) []schema.Refusal {
	out := make([]schema.Refusal, 0, len(refused))
	for _, rf := range refused {
		switch {
		case rf.Index == schema.WholeReport:
		case rf.Index >= 0 && rf.Index < len(part.obs):
			rf.Index = index[part.obs[rf.Index]]
		default:
			rf.Index = unknownIndex
		}
		rf.Block = ""
		out = append(out, rf)
	}
	return out
}

// countAgents counts the agents the accepted observations make, and those
// with no owner. An agent entry counts when the Console took one of its
// observations, and has no owner when it names none. An agent observation no
// entry names counts by its fingerprint, as a Console that reads version 1
// keys agents, and has no owner when none of its observations names a person.
func countAgents(r *schema.Report, form *schema.Report, index, accepted []int) (agents, unowned int) {
	took := map[string]bool{}
	for _, fi := range accepted {
		if obs := r.Observations[index[fi]]; obs.Kind == schema.KindAgent {
			if id := contentID(obs); id != "" {
				took[id] = true
			}
		}
	}
	named := map[string]bool{}
	for _, a := range r.Agents {
		counted := false
		for _, id := range a.Observations {
			named[id] = true
			counted = counted || took[id]
		}
		if counted {
			agents++
			if a.Owner == nil {
				unowned++
			}
		}
	}
	owned := map[string]bool{}
	for _, fi := range accepted {
		obs := r.Observations[index[fi]]
		if obs.Kind != schema.KindAgent {
			continue
		}
		id := contentID(obs)
		if id != "" && named[id] {
			continue
		}
		sent := form.Observations[fi]
		key := "fingerprint:" + sent.Fingerprint
		if sent.Fingerprint == "" {
			key = "observation:" + id
		}
		owned[key] = owned[key] || sent.Person != ""
	}
	for _, o := range owned {
		agents++
		if !o {
			unowned++
		}
	}
	return agents, unowned
}

// answer is the Console's answer to a report it read (see readAnswer).
type answer struct {
	Stored, Updated, Duplicates, AgentsCreated int
	Refused                                    []schema.Refusal
}

// readAnswer reads the Console's answer to a report it read. The Console
// sends every count, zero or not, so a body without them, such as a sign-in
// page or a proxy's own answer, is not the Console's.
func readAnswer(data []byte) (answer, bool) {
	var a struct {
		Stored        *int             `json:"stored"`
		Updated       *int             `json:"updated"`
		Duplicates    *int             `json:"duplicates"`
		AgentsCreated int              `json:"agents_created"`
		Refused       []schema.Refusal `json:"refused"`
	}
	if json.Unmarshal(data, &a) != nil || a.Stored == nil || a.Updated == nil || a.Duplicates == nil ||
		*a.Stored < 0 || *a.Updated < 0 || *a.Duplicates < 0 {
		return answer{}, false
	}
	return answer{
		Stored: *a.Stored, Updated: *a.Updated, Duplicates: *a.Duplicates,
		AgentsCreated: a.AgentsCreated, Refused: a.Refused,
	}, true
}

// errPartRefused is send's answer to a part whose every observation the
// Console refused: nothing of it was kept, and its refusals say why.
var errPartRefused = errors.New("the Console refused every observation in the part")

// reply is one answer to one try.
type reply struct {
	status   int
	ans      answer
	readable bool
	// wait is what Retry-After asks, when waitSet.
	wait    time.Duration
	waitSet bool
}

type pusher struct {
	client           *http.Client
	url, token, user string
	sleep            func(context.Context, time.Duration) error
}

func newPusher(o PushOptions) *pusher {
	var transport http.RoundTripper
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = t.Clone()
	} else {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	user := o.UserAgent
	if user == "" {
		user = "trustabl-discover"
	}
	sleep := o.Sleep
	if sleep == nil {
		sleep = sleepFor
	}
	return &pusher{
		client: &http.Client{
			Transport: transport,
			Timeout:   pushTryTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		url: o.URL, token: o.Token, user: user, sleep: sleep,
	}
}

// send posts one part, trying again while the Console is busy or cannot be
// reached. It returns the Console's answer to a part it took. For a part it
// refused observation by observation (a 400), it returns the refusals and
// errPartRefused.
func (p *pusher) send(ctx context.Context, body []byte, part, parts int) (answer, error) {
	for try := 1; ; try++ {
		rep, err := p.once(ctx, body)
		fail := &PushError{Status: rep.status, Part: part, Parts: parts, Tries: try}
		switch {
		case err != nil:
			if ctx.Err() != nil {
				fail.msg = "the push was stopped"
				return answer{}, fail
			}
			var cert *tls.CertificateVerificationError
			if errors.As(err, &cert) {
				fail.msg = "the Console's certificate was not accepted (" + safeText(cert.Err.Error()) + ")"
				return answer{}, fail
			}
			if try == pushTries {
				fail.msg = fmt.Sprintf("could not reach the Console after %d tries (%s)", try, reason(err))
				return answer{}, fail
			}
		case (rep.status == http.StatusOK || rep.status == http.StatusMultiStatus) && rep.readable:
			return rep.ans, nil
		case busy(rep.status):
			if try == pushTries {
				fail.msg = fmt.Sprintf("the Console was still busy after %d tries (%d)", try, rep.status)
				return answer{}, fail
			}
		default:
			return refusal(fail, rep)
		}
		wait := time.Second << (try - 1)
		if rep.waitSet {
			wait = rep.wait
		}
		if err := p.sleep(ctx, wait); err != nil {
			fail.msg = "the push was stopped"
			return answer{}, fail
		}
	}
}

// once posts the body once.
func (p *pusher) once(ctx context.Context, body []byte) (reply, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", p.user)
	resp, err := p.client.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer resp.Body.Close()
	rep := reply{status: resp.StatusCode}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err == nil {
		rep.ans, rep.readable = readAnswer(data)
	}
	rep.wait, rep.waitSet = retryAfter(resp.Header.Get("Retry-After"))
	return rep, nil
}

// busy reports whether a status is worth another try: the Console, or a
// proxy in front of it, is busy or restarting.
func busy(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryAfter reads a Retry-After header given in seconds, held to 1 to 60
// seconds. A date, or no header, gives false, and the push waits its own
// time.
func retryAfter(h string) (time.Duration, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n < 0 {
		return 0, false
	}
	d := maxRetryWait
	if n < int(maxRetryWait/time.Second) {
		d = time.Duration(n) * time.Second
	}
	return max(d, minRetryWait), true
}

// refusal explains an answer that another try would not change.
func refusal(fail *PushError, rep reply) (answer, error) {
	s, which := rep.status, fail.which()
	switch {
	case s == http.StatusBadRequest && rep.readable && wholeRefusal(rep.ans):
		fail.msg = refusedWhole(rep.ans.Refused[0])
	case s == http.StatusBadRequest && rep.readable && len(rep.ans.Refused) > 0:
		return rep.ans, errPartRefused
	case s == http.StatusBadRequest:
		fail.msg = fmt.Sprintf("the Console refused %s (400)", which)
	case s == http.StatusUnauthorized:
		fail.msg = "the Console did not take the collector token (401); check " + TokenVariable
	case s == http.StatusForbidden:
		fail.msg = "the token writes under another collector name (403); send under the collector name the token was made for"
	case s == http.StatusPreconditionFailed:
		fail.msg = "the Console's collector route is off (412); its operator adds the collector's token " +
			"to INVENTORY_COLLECTOR_TOKENS and restarts the Console"
	case s == http.StatusRequestEntityTooLarge:
		fail.msg = fmt.Sprintf("the Console refused %s as too large (413); a proxy in front of it may take less than 2 MiB", which)
	case s == http.StatusNotFound || s == http.StatusMethodNotAllowed:
		fail.msg = fmt.Sprintf("no collector route answered at that address (%d); check the Console's address", s)
	case s >= 300 && s < 400:
		fail.msg = fmt.Sprintf("the Console answered with a redirect (%d), and a push follows none; send to the address it moved to", s)
	case s == http.StatusOK || s == http.StatusMultiStatus:
		fail.msg = fmt.Sprintf("the answer to %s could not be read as the Console's (%d); check the Console's address", which, s)
	case s >= 500:
		fail.msg = fmt.Sprintf("the Console failed on %s (%d)", which, s)
	default:
		fail.msg = fmt.Sprintf("the Console answered %s with status %d", which, s)
	}
	return answer{}, fail
}

// wholeRefusal reports whether an answer refuses the whole report: one
// refusal of a report field, with nothing kept.
func wholeRefusal(a answer) bool {
	return len(a.Refused) == 1 && a.Refused[0].Index == schema.WholeReport &&
		a.Stored+a.Updated+a.Duplicates == 0
}

// refusedWhole explains a report the Console refused whole.
func refusedWhole(rf schema.Refusal) string {
	switch {
	case rf.Field == "schema_version":
		return "the Console does not read schema version 1, the form this build sends (400); check the Console's address"
	case rf.Field == "reported_at" && (rf.Reason == schema.ReasonFuture || rf.Reason == schema.ReasonTooOld):
		return "the Console refused the report (" + safeText(rf.Text()) + "); check this machine's clock"
	}
	return "the Console refused the report (" + safeText(rf.Text()) + ")"
}

// reason is a failed connection in a few words: the cause the URL error
// wraps, which names a host and port and nothing the request held.
func reason(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return safeText(err.Error())
}

// safeText is text from the Console or the network made safe to print:
// control and format characters replaced, at most 200 characters.
func safeText(s string) string {
	s = clean(s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "..."
	}
	return s
}

func sleepFor(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// WritePushNotes writes a line for each thing a push left out and each thing
// the Console refused, by observation, field and reason. A refusal names no
// value, and what came from the Console is made safe to print.
func WritePushNotes(w io.Writer, res PushResult) {
	for _, rf := range res.LeftOut {
		fmt.Fprintf(w, "push: left out: %s\n", refusalLine(rf))
	}
	for _, rf := range res.Refused {
		fmt.Fprintf(w, "push: refused by the Console: %s\n", refusalLine(rf))
	}
}

func refusalLine(rf schema.Refusal) string {
	text := safeText(rf.Text())
	switch {
	case rf.Index == schema.WholeReport:
		return text
	case rf.Index >= 0:
		return fmt.Sprintf("observations[%d]: %s", rf.Index, text)
	}
	return "an observation it did not name: " + text
}

// PushLine is the line a push prints when the Console took the report.
func PushLine(res PushResult) string {
	return fmt.Sprintf("The Console accepted the report: %d %s, %d with no owner.",
		res.Agents, plural(res.Agents, "agent", "agents"), res.Unowned)
}
