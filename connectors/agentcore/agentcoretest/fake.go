// Package agentcoretest is a fake of the Amazon Bedrock AgentCore control plane the
// AgentCore connector reads, for tests and for a demo with no AWS account:
// the six read operations it calls, in AWS's documented shapes (the service model,
// botocore's bedrock-agentcore-control 2023-06-05), with nextToken pages. It checks
// every request's Signature Version 4 by signing it again with the key it knows, for
// the service bedrock-agentcore, so a client that signs for the wrong service, region
// or key is refused as AWS would refuse it. No real account has been read.
package agentcoretest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/trustabl/shadow-ai/connectors/agentcore"
	"github.com/trustabl/shadow-ai/connectors/internal/awsread/awsreadtest"
)

// The sample account's key: AWS's own documentation example, which no account holds.
const (
	SampleAccessKeyID     = "AKIAIOSFODNN7EXAMPLE"
	SampleSecretAccessKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	SampleAccount         = "123456789012"
)

// Region is one region's control plane.
type Region struct {
	// Runtimes are GetAgentRuntime's answers; the list's are cut from them.
	Runtimes []map[string]any
	// Gateways are GetGateway's answers; the list's are cut from them.
	Gateways []map[string]any
	// Targets are GetGatewayTarget's answers, by gateway id; the list's are cut from
	// them.
	Targets map[string][]map[string]any
}

// Fixture is what the fake account holds.
type Fixture struct {
	AccessKeyID, SecretAccessKey string
	// Regions are the account's regions.
	Regions map[string]Region
	// PageSize is the items per page; 0 means 1, so tests page.
	PageSize int
	// Refuse answers every request in a region with AccessDeniedException.
	Refuse map[string]bool
	// RefuseOps answers these operations with AccessDeniedException, in every region,
	// as a role that may call some and not others.
	RefuseOps map[string]bool
	// Throttle answers the first N calls of each operation with
	// ThrottlingException, as AWS does under load.
	Throttle int
	// Gone answers a Get of these ids with ResourceNotFoundException, as for a
	// resource deleted between the list and the read.
	Gone map[string]bool
	// RepeatToken makes every list answer with the same nextToken forever.
	RepeatToken bool
}

// Server is the fake.
type Server struct {
	*httptest.Server
	fixture Fixture

	mu sync.Mutex
	// Calls counts requests by operation, for tests.
	Calls map[string]int
}

// NewServer starts the fake.
func NewServer(f Fixture) *Server {
	s := newServer(f)
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Handler is the fake's handler, for serving it on a port of its own.
func Handler(f Fixture) http.Handler { return http.HandlerFunc(newServer(f).serve) }

func newServer(f Fixture) *Server {
	if f.PageSize == 0 {
		f.PageSize = 1
	}
	return &Server{fixture: f, Calls: map[string]int{}}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// awsError is the rest-json error: the type in a header, the message in the body.
func awsError(w http.ResponseWriter, status int, kind, message string) {
	w.Header().Set("X-Amzn-ErrorType", kind)
	writeJSON(w, status, map[string]string{"message": message})
}

var (
	credentialScope = regexp.MustCompile(`^AWS4-HMAC-SHA256 Credential=([^/]+)/([0-9]{8})/([a-z0-9-]+)/([a-z0-9-]+)/aws4_request, SignedHeaders=([a-z0-9;-]+), Signature=([0-9a-f]{64})$`)
	runtimePath     = regexp.MustCompile(`^/runtimes/([^/]+)/$`)
	gatewayPath     = regexp.MustCompile(`^/gateways/([^/]+)/$`)
	targetsPath     = regexp.MustCompile(`^/gateways/([^/]+)/targets/$`)
	targetPath      = regexp.MustCompile(`^/gateways/([^/]+)/targets/([^/]+)/$`)
)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	region, ok := s.verify(r)
	if !ok {
		awsError(w, http.StatusForbidden, "InvalidSignatureException", "The request signature we calculated does not match the signature you provided.")
		return
	}
	if s.fixture.Refuse[region] {
		awsError(w, http.StatusForbidden, "AccessDeniedException", "User is not authorized to perform this action")
		return
	}
	data := s.fixture.Regions[region]
	p := r.URL.Path
	switch {
	case r.Method == http.MethodPost && p == "/runtimes/":
		if !s.count(w, "ListAgentRuntimes") {
			return
		}
		s.list(w, r, "agentRuntimes", summaries(data.Runtimes, "agentRuntimeArn", "agentRuntimeId", "agentRuntimeName", "agentRuntimeVersion", "description", "lastUpdatedAt", "status"))
	case r.Method == http.MethodGet && runtimePath.MatchString(p):
		if !s.count(w, "GetAgentRuntime") {
			return
		}
		s.get(w, find(data.Runtimes, "agentRuntimeId", runtimePath.FindStringSubmatch(p)[1]))
	case r.Method == http.MethodGet && p == "/gateways/":
		if !s.count(w, "ListGateways") {
			return
		}
		s.list(w, r, "items", summaries(data.Gateways, "gatewayId", "name", "description", "status", "authorizerType", "protocolType", "createdAt", "updatedAt"))
	case r.Method == http.MethodGet && gatewayPath.MatchString(p):
		if !s.count(w, "GetGateway") {
			return
		}
		s.get(w, find(data.Gateways, "gatewayId", gatewayPath.FindStringSubmatch(p)[1]))
	case r.Method == http.MethodGet && targetsPath.MatchString(p):
		if !s.count(w, "ListGatewayTargets") {
			return
		}
		gw := targetsPath.FindStringSubmatch(p)[1]
		if find(data.Gateways, "gatewayId", gw) == nil {
			awsError(w, http.StatusNotFound, "ResourceNotFoundException", "gateway not found")
			return
		}
		s.list(w, r, "items", summaries(data.Targets[gw], "targetId", "name", "status", "description", "createdAt", "updatedAt", "targetType"))
	case r.Method == http.MethodGet && targetPath.MatchString(p):
		if !s.count(w, "GetGatewayTarget") {
			return
		}
		m := targetPath.FindStringSubmatch(p)
		s.get(w, find(data.Targets[m[1]], "targetId", m[2]))
	default:
		awsError(w, http.StatusNotFound, "UnknownOperationException", "unknown operation")
	}
}

// count records a call, and answers false when the fixture refuses or throttles it,
// having written the answer.
func (s *Server) count(w http.ResponseWriter, op string) bool {
	s.mu.Lock()
	s.Calls[op]++
	n := s.Calls[op]
	s.mu.Unlock()
	switch {
	case s.fixture.RefuseOps[op]:
		awsError(w, http.StatusForbidden, "AccessDeniedException", "User is not authorized to perform "+op)
		return false
	case n <= s.fixture.Throttle:
		awsError(w, http.StatusTooManyRequests, "ThrottlingException", "Rate exceeded")
		return false
	}
	return true
}

// verify checks the request's Signature Version 4 against the fake's key: the
// service must be AgentCore's signing name and the key the fake's. It returns the region
// signed for.
func (s *Server) verify(r *http.Request) (string, bool) {
	m := credentialScope.FindStringSubmatch(r.Header.Get("Authorization"))
	if m == nil || m[1] != s.fixture.AccessKeyID || m[4] != agentcore.SigningName {
		return "", false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return "", false
	}
	region := m[3]
	if err := awsreadtest.CheckSignature(r, body, s.fixture.AccessKeyID, s.fixture.SecretAccessKey, agentcore.SigningName, region); err != nil {
		return "", false
	}
	return region, true
}

// list answers one page of items: maxResults of them from nextToken, the offset.
func (s *Server) list(w http.ResponseWriter, r *http.Request, key string, items []map[string]any) {
	offset := 0
	if t := r.URL.Query().Get("nextToken"); t != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(t, "page-"))
		if err != nil || n < 0 || n > len(items) {
			awsError(w, http.StatusBadRequest, "ValidationException", "invalid nextToken")
			return
		}
		offset = n
	}
	size := s.fixture.PageSize
	if m, err := strconv.Atoi(r.URL.Query().Get("maxResults")); err == nil && m > 0 && m < size {
		size = m
	}
	end := min(offset+size, len(items))
	body := map[string]any{key: items[offset:end]}
	if s.fixture.RepeatToken {
		body["nextToken"] = "page-0"
	} else if end < len(items) {
		body["nextToken"] = "page-" + strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) get(w http.ResponseWriter, item map[string]any) {
	for _, key := range []string{"agentRuntimeId", "gatewayId", "targetId"} {
		if id, ok := item[key].(string); ok && s.fixture.Gone[id] {
			item = nil
		}
	}
	if item == nil {
		awsError(w, http.StatusNotFound, "ResourceNotFoundException", "resource not found")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func find(items []map[string]any, key, value string) map[string]any {
	for _, it := range items {
		if it[key] == value {
			return it
		}
	}
	return nil
}

// summaries cuts each item down to a list's members.
func summaries(items []map[string]any, keep ...string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		s := map[string]any{}
		for _, k := range keep {
			if v, ok := it[k]; ok {
				s[k] = v
			}
		}
		out = append(out, s)
	}
	return out
}
