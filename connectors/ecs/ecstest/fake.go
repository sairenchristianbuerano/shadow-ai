// Package ecstest is a fake of the Amazon ECS API the ECS connector reads,
// for tests and a demo with no AWS account: ListClusters, ListTasks, DescribeTasks
// and DescribeTaskDefinition in AWS's JSON 1.1 protocol and documented shapes, paged by
// nextToken. Every request's Signature Version 4 is signed again with the key the
// fake knows, for the service ecs, and a mismatch is refused. No real account has been
// read.
package ecstest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/trustabl/shadow-ai/connectors/internal/awsread/awsreadtest"
)

// The sample account's key: AWS's own documentation example, which no account holds.
const (
	SampleAccessKeyID     = "AKIAIOSFODNN7EXAMPLE"
	SampleSecretAccessKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	SampleAccount         = "123456789012"
	SampleRegion          = "us-east-1"
)

// Region is one region's clusters.
type Region struct {
	// Clusters are cluster ARNs, each with its running tasks as DescribeTasks writes
	// them.
	Clusters map[string][]map[string]any
	// Definitions are DescribeTaskDefinition's taskDefinition, by ARN.
	Definitions map[string]map[string]any
}

// Fixture is what the fake account holds.
type Fixture struct {
	AccessKeyID, SecretAccessKey string
	Regions                      map[string]Region
	// PageSize is the items per list page; 0 means 1, so tests page.
	PageSize int
	// RefuseDefinitions makes DescribeTaskDefinition answer 400
	// AccessDeniedException, as ECS does for a role without the permission.
	RefuseDefinitions bool
	// RepeatToken makes every list operation answer with the same nextToken
	// forever.
	RepeatToken bool
}

// Server is the fake.
type Server struct {
	*httptest.Server
	fixture Fixture
	mu      sync.Mutex
	// Calls counts operations, for tests.
	Calls map[string]int
}

// NewServer starts the fake.
func NewServer(f Fixture) *Server {
	s := newServer(f)
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Handler is the fake's handler, for a command that serves it on a port of its own.
func Handler(f Fixture) http.Handler { return http.HandlerFunc(newServer(f).serve) }

func newServer(f Fixture) *Server {
	if f.PageSize == 0 {
		f.PageSize = 1
	}
	return &Server{fixture: f, Calls: map[string]int{}}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/x-amz-json-1.1")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func awsError(w http.ResponseWriter, status int, kind, message string) {
	writeJSON(w, status, map[string]string{"__type": kind, "message": message})
}

var scope = regexp.MustCompile(`^AWS4-HMAC-SHA256 Credential=([^/]+)/([0-9]{8})/([a-z0-9-]+)/([a-z0-9-]+)/aws4_request, SignedHeaders=([a-z0-9;-]+), Signature=([0-9a-f]{64})$`)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	region, ok := s.verify(r, body)
	if !ok {
		awsError(w, http.StatusBadRequest, "UnrecognizedClientException", "The security token included in the request is invalid.")
		return
	}
	op, found := strings.CutPrefix(r.Header.Get("X-Amz-Target"), "AmazonEC2ContainerServiceV20141113.")
	if r.Method != http.MethodPost || r.URL.Path != "/" || !found || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" {
		awsError(w, http.StatusBadRequest, "UnknownOperationException", "unknown operation")
		return
	}
	s.mu.Lock()
	s.Calls[op]++
	s.mu.Unlock()
	var in struct {
		Cluster        string   `json:"cluster"`
		DesiredStatus  string   `json:"desiredStatus"`
		NextToken      *string  `json:"nextToken"`
		Tasks          []string `json:"tasks"`
		TaskDefinition string   `json:"taskDefinition"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		awsError(w, http.StatusBadRequest, "SerializationException", "bad body")
		return
	}
	if in.NextToken != nil && *in.NextToken == "" {
		awsError(w, http.StatusBadRequest, "InvalidParameterException", "nextToken may not be empty")
		return
	}
	data := s.fixture.Regions[region]
	switch op {
	case "ListClusters":
		var arns []string
		for arn := range data.Clusters {
			arns = append(arns, arn)
		}
		sortStrings(arns)
		s.page(w, "clusterArns", arns, in.NextToken)
	case "ListTasks":
		tasks, ok := data.Clusters[in.Cluster]
		if !ok {
			awsError(w, http.StatusBadRequest, "ClusterNotFoundException", "Cluster not found.")
			return
		}
		var arns []string
		for _, t := range tasks {
			if in.DesiredStatus == "" || t["desiredStatus"] == in.DesiredStatus {
				arns = append(arns, t["taskArn"].(string))
			}
		}
		s.page(w, "taskArns", arns, in.NextToken)
	case "DescribeTasks":
		if len(in.Tasks) > 100 {
			awsError(w, http.StatusBadRequest, "InvalidParameterException", "too many tasks")
			return
		}
		var out []map[string]any
		for _, want := range in.Tasks {
			for _, t := range data.Clusters[in.Cluster] {
				if t["taskArn"] == want {
					out = append(out, t)
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tasks": out, "failures": []any{}})
	case "DescribeTaskDefinition":
		if s.fixture.RefuseDefinitions {
			awsError(w, http.StatusBadRequest, "AccessDeniedException", "not authorized")
			return
		}
		def, ok := data.Definitions[in.TaskDefinition]
		if !ok {
			awsError(w, http.StatusBadRequest, "ClientException", "Unable to describe task definition.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"taskDefinition": def})
	default:
		awsError(w, http.StatusBadRequest, "UnknownOperationException", "unknown operation")
	}
}

func (s *Server) page(w http.ResponseWriter, key string, items []string, token *string) {
	offset := 0
	if token != nil {
		n, err := strconv.Atoi(strings.TrimPrefix(*token, "page-"))
		if err != nil || n < 0 || n > len(items) {
			awsError(w, http.StatusBadRequest, "InvalidParameterException", "invalid nextToken")
			return
		}
		offset = n
	}
	end := min(offset+s.fixture.PageSize, len(items))
	out := map[string]any{key: items[offset:end]}
	if s.fixture.RepeatToken {
		out["nextToken"] = "page-0"
	} else if end < len(items) {
		out["nextToken"] = "page-" + strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, out)
}

// verify checks the request's signature against the fake's key, for the
// service ecs. It returns the region signed for.
func (s *Server) verify(r *http.Request, body []byte) (string, bool) {
	m := scope.FindStringSubmatch(r.Header.Get("Authorization"))
	if m == nil {
		return "", false
	}
	if err := awsreadtest.CheckSignature(r, body, s.fixture.AccessKeyID, s.fixture.SecretAccessKey, "ecs", m[3]); err != nil {
		return "", false
	}
	return m[3], true
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
