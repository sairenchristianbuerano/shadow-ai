package google

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/internal/idkit"
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// ID is the connector's id, and the provider name its evidence carries.
const ID = "google-workspace"

// Provider is the provider name an observation's evidence carries.
const Provider = ID

// Gap names this connector puts on its output.
const (
	GapTokens        = "google-workspace-tokens"
	GapTokensPartial = "google-workspace-tokens-partial"
	GapTokenSweep    = "google-workspace-token-sweep"
	GapReports       = "google-workspace-reports"
	GapBacklog       = "google-workspace-reports-backlog"
)

const (
	tokenAudience   = "https://oauth2.googleapis.com/token"
	defaultOAuthURL = "https://oauth2.googleapis.com"
	defaultAdminURL = "https://admin.googleapis.com"
	apiOAuth        = "google-oauth"
	apiAdmin        = "google-admin"
	scopeUsers      = "https://www.googleapis.com/auth/admin.directory.user.readonly"
	scopeTokens     = "https://www.googleapis.com/auth/admin.directory.user.security"
	scopeReports    = "https://www.googleapis.com/auth/admin.reports.audit.readonly"
	// usersPerPass bounds the people whose tokens one pass reads.
	usersPerPass = 1000
	// reportLookback is as far back as the Reports API answers.
	reportLookback = 180 * 24 * time.Hour
	// reportWindow is how much of the audit log is read at a time.
	reportWindow = 7 * 24 * time.Hour
	// reportLatency is how late a token event can reach the log (Google says a
	// couple of hours): each pass reads back at least this far.
	reportLatency  = 6 * time.Hour
	maxReportPages = 200
	// clockSkew is how far back an assertion's iat goes, so a Google clock a
	// little behind ours does not refuse it as from the future.
	clockSkew = 60
)

// Connector reads a Google Workspace domain.
type Connector struct{}

// New returns the connector.
func New() *Connector { return &Connector{} }

var (
	customerShape = regexp.MustCompile(`^(my_customer|C[0-9a-z]{5,20})$`)
	saEmail       = regexp.MustCompile(`^[a-z0-9-]{6,30}@[a-z0-9-]{4,30}\.iam\.gserviceaccount\.com$`)
	keyIDShape    = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// serviceAccountKey is the part of a service account's JSON key file the
// connector reads. It never reads token_uri: the token endpoint is Google's,
// whatever a file says.
type serviceAccountKey struct {
	Type         string `json:"type"`
	ClientEmail  string `json:"client_email"`
	PrivateKey   string `json:"private_key"`
	PrivateKeyID string `json:"private_key_id"`
}

// parseKey reads a key file. The last result is why it was refused, or "".
func parseKey(raw string) (*serviceAccountKey, *connector.SigningKey, string) {
	var k serviceAccountKey
	if json.Unmarshal([]byte(raw), &k) != nil || k.Type != "service_account" {
		return nil, nil, "must be the service account's JSON key file"
	}
	if !saEmail.MatchString(k.ClientEmail) || !keyIDShape.MatchString(k.PrivateKeyID) {
		return nil, nil, "must be the service account's JSON key file, as Google downloads it"
	}
	signer, err := connector.ParsePrivateKey(k.PrivateKey)
	if err != nil || signer.Alg != "RS256" {
		return nil, nil, "must hold the service account's RSA private key"
	}
	return &k, signer, ""
}

var scopesRead = []string{scopeUsers, scopeTokens, scopeReports}

// Info describes the connector.
func (*Connector) Info() connector.Info {
	return connector.Info{
		ID:       ID,
		Name:     "Google Workspace",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess},
		Category: connector.CategorySaaS,
		Free:     true,
		Mode:     connector.ModeIncremental,
		Spec: connector.Spec{
			Settings: []connector.Field{
				{Name: "admin_email", Required: true, Check: func(v string) string {
					if !schema.ValidAddress(v) {
						return "must be the address of the admin the service account acts as, in lowercase"
					}
					return ""
				}},
				{Name: "customer", Check: func(v string) string {
					if !customerShape.MatchString(v) {
						return "must be my_customer or the account's customer ID"
					}
					return ""
				}},
			},
			Credentials: []connector.CredentialForm{
				{Name: "service_account_key", Fields: []connector.Field{{Name: "service_account_key", Required: true, Check: func(v string) string {
					_, _, why := parseKey(v)
					return why
				}}}},
			},
			Requirements: []string{
				"A service account with a JSON key, in a Google Cloud project with the Admin SDK API enabled, granted domain-wide delegation of admin.directory.user.readonly, admin.directory.user.security and admin.reports.audit.readonly in the Google Admin console, and an admin for it to act as who may read users, their security settings and the audit log.",
				"People's current grants are read a thousand people a pass, so a larger domain is only partly covered. The token audit log answers 180 days back and runs a couple of hours behind.",
			},
			Permissions: append([]string(nil), scopesRead...),
		},
		Probes: []connector.Probe{
			{Kind: connector.ProbeCommand, Name: "gcloud"},
			{Kind: connector.ProbeFile, Name: "~/.config/gcloud/configurations/config_default", OS: "darwin"},
			{Kind: connector.ProbeFile, Name: "~/.config/gcloud/configurations/config_default", OS: "linux"},
			{Kind: connector.ProbeFile, Name: "~/AppData/Roaming/gcloud/configurations/config_default", OS: "windows"},
			{Kind: connector.ProbeEnv, Name: "GOOGLE_APPLICATION_CREDENTIALS"},
			{Kind: connector.ProbeEnv, Name: "TRUSTABL_GOOGLE_WORKSPACE_ADMIN_EMAIL"},
		},
		Budgets: []connector.Budget{{API: apiOAuth, Requests: 10}, {API: apiAdmin, Requests: 1500}},
	}
}

// cursor is where the last pass stopped.
type cursor struct {
	UsersPage    string `json:"users_page,omitempty"`
	ReportsSince string `json:"reports_since,omitempty"`
}

// found is an agent observation with the app name its grant carries, and the
// record that named the person.
type found struct {
	obs    schema.Observation
	app    string
	record schema.Evidence
}

type pass struct {
	in     connector.Input
	admin  string
	oauth  string
	key    *serviceAccountKey
	signer *connector.SigningKey
	bundle *signatures.Bundle
	out    *connector.Output
	st     cursor
	next   cursor
}

// Sync does one pass. A source that cannot be read this time is a gap, and the
// other is still read; only a refused credential fails the pass.
func (c *Connector) Sync(ctx context.Context, in connector.Input) (*connector.Output, error) {
	key, signer, why := parseKey(in.Credential["service_account_key"])
	if why != "" {
		return nil, connector.Problemf(connector.CodeNotConnected, "the service account key could not be read")
	}
	bundle, err := idkit.Bundle(in)
	if err != nil {
		return nil, err
	}
	admin, err := in.Client.BaseURL(in.Endpoint(apiAdmin, defaultAdminURL))
	if err != nil {
		return nil, err
	}
	oauth, err := in.Client.BaseURL(in.Endpoint(apiOAuth, defaultOAuthURL))
	if err != nil {
		return nil, err
	}
	p := &pass{in: in, admin: admin.String(), oauth: oauth.String(), key: key, signer: signer, bundle: bundle, out: &connector.Output{}}
	if json.Unmarshal([]byte(in.Cursor), &p.st) != nil {
		p.st = cursor{}
	}
	p.next = p.st
	tokens, err := p.observeTokens(ctx)
	if cerr := ctx.Err(); cerr != nil {
		return nil, cerr
	}
	if err := p.sourceFailed(GapTokens, err); err != nil {
		return nil, err
	}
	grants, err := p.observeReports(ctx)
	if cerr := ctx.Err(); cerr != nil {
		return nil, cerr
	}
	if err := p.sourceFailed(GapReports, err); err != nil {
		return nil, err
	}
	sink := &idkit.Sink{Provider: Provider, ClientNamespace: Provider, Role: connector.RoleFound, Grants: true, People: true}
	for _, f := range append(tokens, grants...) {
		sink.Add(f.obs, idkit.Extra{App: f.app, PersonEvidence: f.record})
	}
	p.out.Observations = sink.Observations()
	b, err := json.Marshal(p.next)
	if err != nil {
		return nil, connector.Problemf(connector.CodeProviderError, "the cursor could not be written")
	}
	p.out.Cursor = string(b)
	return p.out, nil
}

// sourceFailed turns a source's failure into its gap, so the other source is
// still read, unless the credential itself was refused, which fails the pass.
func (p *pass) sourceFailed(gap string, err error) error {
	if err == nil {
		return nil
	}
	prob := connector.ProblemOf(err)
	var asProblem *connector.Problem
	if errors.As(err, &asProblem) && prob.Code == connector.CodeCredentialRefused {
		return err
	}
	idkit.Gap(p.out, p.in.Log, gap, idkit.ReadCode(err), "This source could not be read this pass: "+prob.Message+". The next pass tries again.")
	return nil
}

// assertion signs the JWT bearer assertion for scopes. A non-empty sub asks to
// act as that user, which is what domain-wide delegation allows; empty asks for
// a token for the service account itself.
func assertion(k *serviceAccountKey, signer *connector.SigningKey, sub string, scopes []string) (string, error) {
	iat := time.Now().Unix() - clockSkew
	claims := map[string]any{
		"iss": k.ClientEmail, "scope": strings.Join(scopes, " "),
		"aud": tokenAudience, "iat": iat, "exp": iat + 3600,
	}
	if sub != "" {
		claims["sub"] = sub
	}
	return signer.SignJWT(map[string]any{"kid": k.PrivateKeyID}, claims)
}

// requestToken gets an access token for scopes with the JWT bearer grant. A
// refusal that says delegation does not cover the scopes is ok=false with no
// error: the source it is for is a gap.
func requestToken(ctx context.Context, client *connector.Client, oauthBase string, k *serviceAccountKey, signer *connector.SigningKey, sub string, scopes ...string) (string, bool, error) {
	resp, err := client.Do(ctx, func() (*connector.Request, error) {
		a, err := assertion(k, signer, sub, scopes)
		if err != nil {
			return nil, err
		}
		return &connector.Request{
			Method: http.MethodPost, URL: oauthBase + "/token", Template: "/token", API: apiOAuth,
			Form: url.Values{
				"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
				"assertion":  {a},
			},
		}, nil
	})
	if err != nil {
		switch code := connector.CodeOf(err); {
		case code == "unauthorized_client" || code == "access_denied":
			return "", false, nil
		case connector.IsStatus(err, http.StatusBadRequest, http.StatusUnauthorized):
			if code == "" {
				code = "no error code"
			}
			return "", false, connector.Problemf(connector.CodeCredentialRefused, "Google refused the service account (%s)", code)
		}
		return "", false, err
	}
	var body struct {
		AccessToken string `json:"access_token"`
	}
	if resp.JSON(&body) != nil || body.AccessToken == "" {
		return "", false, connector.Problemf(connector.CodeProviderError, "Google's token answer was not the JSON its API documents")
	}
	return body.AccessToken, true, nil
}

// token gets an access token for scopes, as the admin.
func (p *pass) token(ctx context.Context, scopes ...string) (string, bool, error) {
	return requestToken(ctx, p.in.Client, p.oauth, p.key, p.signer, p.in.Settings["admin_email"], scopes...)
}

func (p *pass) get(ctx context.Context, token, path, template string, q url.Values, out any) error {
	u := p.admin + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	_, err := p.in.Client.GetJSON(ctx, connector.Request{
		URL: u, Template: template, API: apiAdmin,
		Header: http.Header{"Authorization": {"Bearer " + token}},
	}, out)
	return err
}

// refusal says why Google refused a source: a sentence when a setting explains
// it, "" when it was a plain permission refusal, and "-" when it was something
// else.
func refusal(err error, what string) string {
	switch connector.CodeOf(err) {
	case "accessNotConfigured", "SERVICE_DISABLED":
		return "The Admin SDK API is not enabled in the service account's Google Cloud project, so " + what + " cannot be read."
	}
	if connector.IsStatus(err, http.StatusUnauthorized, http.StatusForbidden) {
		return ""
	}
	return "-"
}

// observeTokens reads a budget of people's current grants.
func (p *pass) observeTokens(ctx context.Context) ([]found, error) {
	const reason = "The service account cannot read people's tokens: grant it domain-wide delegation of admin.directory.user.readonly and admin.directory.user.security, and act as an admin who may read users' security settings."
	token, ok, err := p.token(ctx, scopeUsers, scopeTokens)
	if err != nil {
		return nil, err
	}
	if !ok {
		idkit.Gap(p.out, p.in.Log, GapTokens, connector.CodeMissingPermission, reason)
		return nil, nil
	}
	customer := p.in.Settings["customer"]
	if customer == "" {
		customer = "my_customer"
	}
	type user struct {
		ID           string `json:"id"`
		PrimaryEmail string `json:"primaryEmail"`
		Suspended    bool   `json:"suspended"`
	}
	var out []found
	pageToken := p.st.UsersPage
	read, skipped := 0, 0
	reset := false
	var failed error
	budgetSpent := false
	startToken := pageToken
sweep:
	for read < usersPerPass {
		startToken = pageToken
		q := url.Values{"customer": {customer}, "maxResults": {"500"}, "projection": {"basic"}, "orderBy": {"email"}}
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		var page struct {
			Users         []user `json:"users"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := p.get(ctx, token, "/admin/directory/v1/users", "/admin/directory/v1/users", q, &page); err != nil {
			if pageToken != "" && !reset && connector.IsStatus(err, http.StatusBadRequest) {
				// A page token lasts a few days: one kept over a pause is refused.
				// The sweep starts over.
				pageToken, reset = "", true
				continue
			}
			switch why := refusal(err, "people's tokens"); why {
			case "":
				idkit.Gap(p.out, p.in.Log, GapTokens, connector.CodeMissingPermission, reason)
				return nil, nil
			case "-":
				if errors.Is(err, connector.ErrBudgetSpent) {
					budgetSpent = true
					break sweep
				}
				return out, err
			default:
				idkit.Gap(p.out, p.in.Log, GapTokens, connector.CodeMissingPermission, why)
				return out, nil
			}
		}
		p.out.Read += len(page.Users)
		for _, u := range page.Users {
			read++
			if u.Suspended {
				continue
			}
			obs, err := p.userTokens(ctx, token, u.ID, strings.ToLower(u.PrimaryEmail))
			if err != nil {
				if cerr := ctx.Err(); cerr != nil {
					return nil, cerr
				}
				if connector.ProblemOf(err).Code == connector.CodeCredentialRefused {
					return nil, err
				}
				if errors.Is(err, connector.ErrBudgetSpent) {
					// Nobody else can be read this pass: keep what was read, and the
					// next pass starts again at this page.
					budgetSpent = true
					break sweep
				}
				if refusal(err, "") == "-" {
					// A failure for one person costs that person, not the rest.
					failed = err
					continue
				}
				// The admin may not read this one person's tokens (a super admin's,
				// say): the rest are still read.
				skipped++
				continue
			}
			out = append(out, obs...)
		}
		pageToken = page.NextPageToken
		if pageToken == "" {
			break
		}
	}
	if budgetSpent {
		idkit.Gap(p.out, p.in.Log, GapTokensPartial, connector.CodeBudgetSpent, "The pass's request budget ran out before everyone's tokens were read, so the rest are not seen.")
		p.out.Read++
		p.next.UsersPage = startToken
		return out, nil
	}
	if skipped > 0 && skipped == read && failed == nil {
		idkit.Gap(p.out, p.in.Log, GapTokens, connector.CodeMissingPermission, reason)
		return nil, nil
	}
	if failed != nil {
		idkit.Gap(p.out, p.in.Log, GapTokensPartial, idkit.ReadCode(failed), "Some people's tokens could not be read this pass. The next pass tries again.")
	} else if skipped > 0 {
		idkit.Gap(p.out, p.in.Log, GapTokensPartial, connector.CodePartial, "Some people's tokens could not be read: the admin the service account acts as may not read theirs, a super admin's say.")
	}
	p.out.Read++
	p.next.UsersPage = pageToken
	if pageToken != "" {
		idkit.Gap(p.out, p.in.Log, GapTokenSweep, connector.CodeLimitReached, "People's grants are read a thousand people a pass, and this pass did not reach everyone.")
	}
	return out, nil
}

// userTokens reads one person's current grants, and keeps those of known agents.
func (p *pass) userTokens(ctx context.Context, token, userID, person string) ([]found, error) {
	var list struct {
		Items []struct {
			ClientID    string   `json:"clientId"`
			DisplayText string   `json:"displayText"`
			Scopes      []string `json:"scopes"`
		} `json:"items"`
	}
	if err := p.get(ctx, token, "/admin/directory/v1/users/"+url.PathEscape(userID)+"/tokens", "/admin/directory/v1/users/{id}/tokens", nil, &list); err != nil {
		if connector.IsStatus(err, http.StatusNotFound) {
			return nil, nil
		}
		return nil, err
	}
	p.out.Read += len(list.Items)
	var out []found
	for _, t := range list.Items {
		if t.ClientID == "" {
			continue
		}
		m, ok := p.bundle.MatchGrant(signatures.Grant{Provider: Provider, ClientID: t.ClientID, Name: t.DisplayText})
		if !ok {
			continue
		}
		if !schema.ValidAddress(person) {
			p.out.Unattributed++
			continue
		}
		evidence := schema.Evidence{"kind": "oauth_grant", "provider": Provider, "client_id": t.ClientID}
		p.addScopes(evidence, t.Scopes)
		record := schema.Evidence{"kind": "api_record", "provider": Provider, "endpoint": "/admin/directory/v1/users/{userKey}/tokens"}
		out = append(out, found{observation(m, t.ClientID, person, idkit.UTCSecond(p.in.Now), evidence), m.Agent.Name, record})
	}
	return out, nil
}

// addScopes puts the scopes the schema takes into evidence, and names a gap when
// it left some out.
func (p *pass) addScopes(evidence schema.Evidence, scopes []string) {
	valid, leftOut := schema.ValidScopes(scopes)
	if len(valid) > 0 {
		evidence["scopes"] = valid
	}
	if leftOut > 0 {
		idkit.Gap(p.out, p.in.Log, connector.GapValuesLeftOut, connector.CodeValuesLeftOut, "Some scopes of a grant were left out, because the report does not take them.")
	}
}

// activity is the part of a Reports API activity the connector reads.
type activity struct {
	ID struct {
		Time string `json:"time"`
	} `json:"id"`
	Actor struct {
		Email string `json:"email"`
	} `json:"actor"`
	Events []struct {
		Name       string `json:"name"`
		Parameters []struct {
			Name       string   `json:"name"`
			Value      string   `json:"value"`
			MultiValue []string `json:"multiValue"`
		} `json:"parameters"`
	} `json:"events"`
}

// observeReports reads the authorize events a week at a time: one observation
// per grant event, at its own time, so reading an event again stores nothing
// new. Given a cursor, it reads on from it, oldest week first. Without one, it
// reads the last 180 days newest week first, so a pass that stops at its budget
// leaves out the oldest weeks, never the newest.
func (p *pass) observeReports(ctx context.Context) ([]found, error) {
	const reason = "The service account cannot read the token audit log: grant it domain-wide delegation of admin.reports.audit.readonly, and act as an admin who may read reports."
	token, ok, err := p.token(ctx, scopeReports)
	if err != nil {
		return nil, err
	}
	if !ok {
		idkit.Gap(p.out, p.in.Log, GapReports, connector.CodeMissingPermission, reason)
		return nil, nil
	}
	now := p.in.Now.UTC().Truncate(time.Second)
	since := now.Add(-reportLookback)
	resumed := false
	if t, err := time.Parse(time.RFC3339, p.st.ReportsSince); err == nil && t.After(since) {
		since, resumed = t, true
	}
	var out []found
	seen := map[string]bool{}
	pages := 0
	for _, w := range weeks(since, now, !resumed) {
		obs, complete, err := p.readWindow(ctx, token, w.start, w.end, &pages, seen)
		out = append(out, obs...)
		if err != nil {
			// The weeks read stay. Read on from a cursor, the next pass goes
			// on from this week. Read newest first, it reads the 180 days again.
			if resumed && w.start.After(since) {
				p.next.ReportsSince = w.start.Format(time.RFC3339)
			}
			switch why := refusal(err, "the token audit log"); why {
			case "":
				idkit.Gap(p.out, p.in.Log, GapReports, connector.CodeMissingPermission, reason)
				return out, nil
			case "-":
				return out, err
			default:
				idkit.Gap(p.out, p.in.Log, GapReports, connector.CodeMissingPermission, why)
				return out, nil
			}
		}
		if !complete {
			// Read newest first, the next pass reads on from now, as after a
			// read to the end. Read on from a cursor, it goes on from this week.
			left, next := "the oldest weeks are not seen", now.Add(-reportLatency)
			if resumed {
				left, next = "the rest are not seen", w.start
			}
			idkit.Gap(p.out, p.in.Log, GapBacklog, connector.CodeLimitReached, "The token audit log holds more grants than one pass reads, so "+left+".")
			p.next.ReportsSince = next.Format(time.RFC3339)
			p.out.Read++
			return out, nil
		}
	}
	// Read to now: the next pass reads back as far as an event can arrive late.
	p.next.ReportsSince = now.Add(-reportLatency).Format(time.RFC3339)
	p.out.Read++
	return out, nil
}

// week is one window of the audit log a pass reads, from start to end.
type week struct{ start, end time.Time }

// weeks splits since to now into the windows a pass reads, a week at a time,
// oldest first, or newest first.
func weeks(since, now time.Time, newestFirst bool) []week {
	var out []week
	for start := since; start.Before(now); start = start.Add(reportWindow) {
		end := start.Add(reportWindow)
		if end.After(now) {
			end = now
		}
		out = append(out, week{start, end})
	}
	if newestFirst {
		slices.Reverse(out)
	}
	return out
}

// readWindow reads every authorize event from start to end, within the pass's
// page budget, and says whether it read them all.
func (p *pass) readWindow(ctx context.Context, token string, start, end time.Time, pages *int, seen map[string]bool) ([]found, bool, error) {
	q := url.Values{"eventName": {"authorize"}, "startTime": {start.Format(time.RFC3339)}, "endTime": {end.Format(time.RFC3339)}, "maxResults": {"1000"}}
	var out []found
	for {
		if *pages == maxReportPages {
			return out, false, nil
		}
		*pages++
		var page struct {
			Items         []activity `json:"items"`
			NextPageToken string     `json:"nextPageToken"`
		}
		const path = "/admin/reports/v1/activity/users/all/applications/token"
		if err := p.get(ctx, token, path, path, q, &page); err != nil {
			return out, false, err
		}
		p.out.Read += len(page.Items)
		for _, a := range page.Items {
			out = append(out, p.grantEvents(a, seen)...)
		}
		if page.NextPageToken == "" {
			return out, true, nil
		}
		q.Set("pageToken", page.NextPageToken)
	}
}

// grantEvents turns an activity's authorize events of known agents into
// observations.
func (p *pass) grantEvents(a activity, seen map[string]bool) []found {
	at, err := time.Parse(time.RFC3339Nano, a.ID.Time)
	if err != nil {
		return nil
	}
	when := idkit.UTCSecond(at)
	var out []found
	for _, e := range a.Events {
		if e.Name != "authorize" {
			continue
		}
		var client, app string
		var scopes []string
		for _, prm := range e.Parameters {
			switch prm.Name {
			case "client_id":
				client = prm.Value
			case "app_name":
				app = prm.Value
			case "scope":
				scopes = append(scopes, prm.MultiValue...)
				scopes = append(scopes, strings.Fields(prm.Value)...)
			}
		}
		m, ok := p.bundle.MatchGrant(signatures.Grant{Provider: Provider, ClientID: client, Name: app})
		if !ok || client == "" {
			continue
		}
		person := strings.ToLower(a.Actor.Email)
		if !schema.ValidAddress(person) {
			p.out.Unattributed++
			continue
		}
		evidence := schema.Evidence{"kind": "oauth_grant", "provider": Provider, "client_id": client, "granted_at": when}
		p.addScopes(evidence, scopes)
		valid, _ := evidence["scopes"].([]string)
		key := client + " " + person + " " + when + " " + strings.Join(valid, " ")
		if seen[key] {
			continue
		}
		seen[key] = true
		record := schema.Evidence{"kind": "log_event", "provider": Provider, "event": "authorize", "at": when}
		out = append(out, found{observation(m, client, person, when, evidence), m.Agent.Name, record})
	}
	return out
}

func observation(m signatures.GrantMatch, client, person, at string, evidence schema.Evidence) schema.Observation {
	return schema.Observation{
		Kind:        schema.KindAgent,
		Source:      "saas:" + Provider,
		ObservedAt:  at,
		Layer:       4,
		AgentType:   "personal_agent",
		Name:        m.Agent.Name,
		Fingerprint: "oauth:" + client + ":" + person,
		Confidence:  m.Confidence,
		Evidence:    evidence,
		Person:      person,
	}
}
