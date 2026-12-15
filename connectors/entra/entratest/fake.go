// Package entratest is a stand-in for Microsoft Entra ID and Microsoft Graph,
// for the tests of the entra and m365 connectors. It serves the v2.0 token
// endpoint and the Graph v1.0 reads those connectors make, with Graph's paging,
// refusals and throttling. It only reads: there is no route that changes
// anything. Its tokens are counters, never random values.
package entratest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The names of the reads, as Fake.Deny and Fake.RefuseToken take them.
const (
	ReadGrants       = "grants"
	ReadApps         = "apps"
	ReadUsers        = "users"
	ReadSignIns      = "signins"
	ReadTeams        = "teams"
	ReadOrganization = "organization"
)

// Fake is a stand-in Entra tenant. Fill its fields before calling Handler, or
// change them later through the setters, which are safe to call while it serves.
type Fake struct {
	TenantID     string
	ClientID     string
	ClientSecret string
	// NoPremium refuses the sign-in log as a tenant without Entra ID P1 or P2
	// does.
	NoPremium bool
	// Deny names the reads refused for a missing permission (403): grants,
	// apps, users, signins, teams, organization.
	Deny map[string]bool
	// ThrottleFirst answers the first Graph read 429 with Retry-After: 1.
	ThrottleFirst bool

	Grants            []map[string]any
	ServicePrincipals map[string]map[string]any
	Users             map[string]map[string]any
	SignIns           []map[string]any
	// AppRoleAssignments are each service principal's application permissions,
	// by its object id, and TeamGrants each team's resource-specific consents,
	// by team id: what the Microsoft 365 connector reads. Deny takes "teams"
	// for both teams reads.
	AppRoleAssignments map[string][]map[string]any
	TeamGrants         map[string][]map[string]any
	// FailTeams makes one team's consents fail, as a team being deleted can.
	FailTeams map[string]bool
	// FailPage makes one request of a read answer 500: the read's name to the
	// number of the request, counted from 1, so a read of several pages can fail
	// on a later one.
	FailPage map[string]int
	// FailPrincipals makes the read of one service principal, by object id,
	// answer 500.
	FailPrincipals map[string]bool
	// PageSize caps the items on a page, so a read pages.
	PageSize int

	mu        sync.Mutex
	tokens    map[string]bool
	tokenSeq  int
	idSeq     int
	refuse    map[string]bool
	refuseAll bool
	throttled bool
	requests  []string
	hits      map[string]int
}

// IssueToken makes a token the stand-in accepts as a Graph bearer, and returns
// it. It is the same kind of token the token endpoint hands out, a counter such
// as fake-token-0000000001, for a test of the access token form.
func (f *Fake) IssueToken() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.issue()
}

func (f *Fake) issue() string {
	if f.tokens == nil {
		f.tokens = map[string]bool{}
	}
	f.tokenSeq++
	tok := fmt.Sprintf("fake-token-%010d", f.tokenSeq)
	f.tokens[tok] = true
	return tok
}

// RefuseToken makes the stand-in answer 401 to the reads named, whatever token
// they carry, as Graph does for a token it will not take. With no name it
// refuses every read. Calling it again adds to what is refused.
func (f *Fake) RefuseToken(reads ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(reads) == 0 {
		f.refuseAll = true
		return
	}
	if f.refuse == nil {
		f.refuse = map[string]bool{}
	}
	for _, r := range reads {
		f.refuse[r] = true
	}
}

// SetNoPremium takes the tenant's P1 or P2 licence away, or gives it back.
func (f *Fake) SetNoPremium(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.NoPremium = v
}

// AddSignIn adds an entry to the sign-in log.
func (f *Fake) AddSignIn(s map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.SignIns = append(f.SignIns, s)
}

// Requests lists what the stand-in was asked, as METHOD /path, in order.
func (f *Fake) Requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

// Handler serves the tenant: the token endpoint at /{tenant}/oauth2/v2.0/token,
// and Graph both under /v1.0, as the real address has it, and at the root, for
// a golden set's recording, which points the Graph endpoint at the server's
// base.
func (f *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{tenant}/oauth2/v2.0/token", f.token)
	for _, prefix := range []string{"/v1.0", ""} {
		mux.HandleFunc("GET "+prefix+"/organization", f.graph(ReadOrganization, f.organization))
		mux.HandleFunc("GET "+prefix+"/oauth2PermissionGrants", f.graph(ReadGrants, f.grants))
		mux.HandleFunc("GET "+prefix+"/servicePrincipals/{id}", f.graph(ReadApps, f.servicePrincipal))
		mux.HandleFunc("GET "+prefix+"/servicePrincipals", f.graph(ReadApps, f.servicePrincipals))
		mux.HandleFunc("GET "+prefix+"/servicePrincipals/{id}/appRoleAssignments", f.graph(ReadApps, f.appRoleAssignments))
		mux.HandleFunc("GET "+prefix+"/users/{id}", f.graph(ReadUsers, f.user))
		mux.HandleFunc("GET "+prefix+"/auditLogs/signIns", f.graph(ReadSignIns, f.signIns))
		mux.HandleFunc("GET "+prefix+"/teams", f.graph(ReadTeams, f.teams))
		mux.HandleFunc("GET "+prefix+"/teams/{id}/permissionGrants", f.graph(ReadTeams, f.teamGrants))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		mux.ServeHTTP(w, r)
	})
}

func (f *Fake) graphError(w http.ResponseWriter, status int, code, message string) {
	f.mu.Lock()
	f.idSeq++
	id := "req-" + strconv.Itoa(f.idSeq)
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
		"code": code, "message": message,
		"innerError": map[string]any{"request-id": id, "client-request-id": id},
	}})
}

func oauthError(w http.ResponseWriter, status int, code, description string, codes ...int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := map[string]any{"error": code, "error_description": description}
	if len(codes) > 0 {
		body["error_codes"] = codes
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (f *Fake) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.PathValue("tenant") != f.TenantID {
		oauthError(w, 400, "invalid_request", "AADSTS90002: Tenant not found.")
		return
	}
	if r.Form.Get("client_id") != f.ClientID || r.Form.Get("client_secret") != f.ClientSecret {
		oauthError(w, 401, "invalid_client", "AADSTS7000215: Invalid client secret provided.", 7000215)
		return
	}
	if r.Form.Get("scope") != "https://graph.microsoft.com/.default" || r.Form.Get("grant_type") != "client_credentials" {
		oauthError(w, 400, "invalid_scope", "AADSTS70011: The provided request must include a 'scope' input parameter.")
		return
	}
	tok := f.IssueToken()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "Bearer", "expires_in": 3599, "access_token": tok})
}

// graph checks the token, throttling and a refusal for a missing permission,
// then serves the read.
func (f *Fake) graph(name string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, tok, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		f.mu.Lock()
		known := f.tokens[tok]
		refused := f.refuseAll || f.refuse[name]
		throttle := f.ThrottleFirst && !f.throttled
		if throttle {
			f.throttled = true
		}
		noPremium := f.NoPremium
		if f.hits == nil {
			f.hits = map[string]int{}
		}
		f.hits[name]++
		failNow := f.FailPage[name] == f.hits[name]
		f.mu.Unlock()
		if scheme != "Bearer" || !known || refused {
			f.graphError(w, 401, "InvalidAuthenticationToken", "Access token is empty or invalid.")
			return
		}
		if throttle {
			w.Header().Set("Retry-After", "1")
			f.graphError(w, 429, "TooManyRequests", "Please retry again later.")
			return
		}
		if name == ReadSignIns && noPremium {
			f.graphError(w, 403, "Authentication_RequestFromNonPremiumTenantOrB2CTenant", "Neither tenant is B2C or tenant doesn't have premium license")
			return
		}
		if f.Deny[name] {
			f.graphError(w, 403, "Authorization_RequestDenied", "Insufficient privileges to complete the operation.")
			return
		}
		if failNow {
			f.graphError(w, 500, "InternalServerError", "Failed to execute backend request.")
			return
		}
		h(w, r)
	}
}

// page writes one page of items, with an @odata.nextLink while more remain.
func (f *Fake) page(w http.ResponseWriter, r *http.Request, items []map[string]any) {
	size := 100
	if t, err := strconv.Atoi(r.URL.Query().Get("$top")); err == nil && t > 0 {
		size = t
	}
	if f.PageSize > 0 && f.PageSize < size {
		size = f.PageSize
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("$skiptoken"))
	end := min(start+size, len(items))
	out := map[string]any{"value": items[min(start, len(items)):end]}
	if end < len(items) {
		q := r.URL.Query()
		q.Set("$skiptoken", strconv.Itoa(end))
		out["@odata.nextLink"] = "http://" + r.Host + r.URL.Path + "?" + q.Encode()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func write(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// organization answers the whoami a check of a credential makes.
func (f *Fake) organization(w http.ResponseWriter, _ *http.Request) {
	write(w, map[string]any{"value": []map[string]any{{"id": DemoOrganizationID}}})
}

func (f *Fake) grants(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	items := append([]map[string]any{}, f.Grants...)
	f.mu.Unlock()
	f.page(w, r, items)
}

// servicePrincipals lists the tenant's service principals, in id order.
func (f *Fake) servicePrincipals(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	ids := make([]string, 0, len(f.ServicePrincipals))
	for id := range f.ServicePrincipals {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, f.ServicePrincipals[id])
	}
	f.mu.Unlock()
	f.page(w, r, items)
}

func (f *Fake) appRoleAssignments(w http.ResponseWriter, r *http.Request) {
	items := f.AppRoleAssignments[r.PathValue("id")]
	if items == nil {
		items = []map[string]any{}
	}
	f.page(w, r, items)
}

// teams lists the teams, in id order.
func (f *Fake) teams(w http.ResponseWriter, r *http.Request) {
	ids := make([]string, 0, len(f.TeamGrants))
	for id := range f.TeamGrants {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, map[string]any{"id": id})
	}
	f.page(w, r, items)
}

func (f *Fake) teamGrants(w http.ResponseWriter, r *http.Request) {
	if f.FailTeams[r.PathValue("id")] {
		f.graphError(w, 500, "InternalServerError", "Failed to execute backend request.")
		return
	}
	items, ok := f.TeamGrants[r.PathValue("id")]
	if !ok {
		f.graphError(w, 404, "NotFound", "No team found with Group Id.")
		return
	}
	if items == nil {
		items = []map[string]any{}
	}
	write(w, map[string]any{"value": items})
}

func (f *Fake) servicePrincipal(w http.ResponseWriter, r *http.Request) {
	if f.FailPrincipals[r.PathValue("id")] {
		f.graphError(w, 500, "InternalServerError", "Failed to execute backend request.")
		return
	}
	sp, ok := f.ServicePrincipals[r.PathValue("id")]
	if !ok {
		f.graphError(w, 404, "Request_ResourceNotFound", "Resource does not exist or one of its queried reference-property objects are not present.")
		return
	}
	write(w, sp)
}

func (f *Fake) user(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u, ok := f.Users[id]
	if !ok {
		// Graph also finds a user by userPrincipalName.
		for objectID, candidate := range f.Users {
			if upn, _ := candidate["userPrincipalName"].(string); upn != "" && strings.EqualFold(upn, id) {
				u, ok = map[string]any{"id": objectID}, true
				for k, v := range candidate {
					u[k] = v
				}
			}
		}
	}
	if !ok {
		f.graphError(w, 404, "Request_ResourceNotFound", "Resource does not exist or one of its queried reference-property objects are not present.")
		return
	}
	write(w, u)
}

// signIns serves the sign-in log, honoring "createdDateTime ge <time>" and the
// order asked for.
func (f *Fake) signIns(w http.ResponseWriter, r *http.Request) {
	var since time.Time
	if q := r.URL.Query().Get("$filter"); q != "" {
		v, ok := strings.CutPrefix(q, "createdDateTime ge ")
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
		if !ok || err != nil {
			f.graphError(w, 400, "BadRequest", "Invalid filter clause")
			return
		}
		since = t
	}
	var items []map[string]any
	f.mu.Lock()
	all := append([]map[string]any(nil), f.SignIns...)
	f.mu.Unlock()
	for _, s := range all {
		t, err := time.Parse(time.RFC3339Nano, fmt.Sprint(s["createdDateTime"]))
		if err == nil && !t.Before(since) {
			items = append(items, s)
		}
	}
	asc := strings.Contains(r.URL.Query().Get("$orderby"), "asc")
	sort.SliceStable(items, func(i, j int) bool {
		a, b := fmt.Sprint(items[i]["createdDateTime"]), fmt.Sprint(items[j]["createdDateTime"])
		if asc {
			return a < b
		}
		return a > b
	})
	if items == nil {
		items = []map[string]any{}
	}
	f.page(w, r, items)
}
