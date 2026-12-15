// Package kubetest is a fake of the Kubernetes API the cluster connector reads,
// for tests and a demo with no cluster. Its sample is a recording: the pods and
// jobs a real k3s v1.31.4 cluster in Docker listed for the connector's read-only
// service account, with sample workloads deployed (server bookkeeping dropped).
// It serves them over TLS, pages them by continue token, and checks the bearer
// token. Registry serves one image's manifest and config, for a test of the repo
// link.
package kubetest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

//go:embed testdata/pods.json
var recordedPods []byte

//go:embed testdata/jobs.json
var recordedJobs []byte

// SampleToken is the fake's bearer token. It is not a cluster's.
const SampleToken = "kube-fake-token-for-tests-only"

// The recording's names.
const (
	SampleAgentImage = "l11-registry:5000/support-agent@sha256:4a2225c775a2e8735f73d9e61fa1aade5a26554e8ea6dd088bf3c2b7b86d05db"
	SampleBusybox    = "sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec"
)

// Fixture is what the fake cluster holds: the items of each list, as the API
// writes them.
type Fixture struct {
	// Token is the bearer token the fake asks for. Empty asks for none, as for
	// a client that proves itself with a certificate.
	Token string
	Pods  []map[string]any
	Jobs  []map[string]any
	// PageSize is the items per page; 0 means 3, so tests page.
	PageSize int
	// RefuseJobs answers the job list with 403, as for an account that may not
	// list jobs.
	RefuseJobs bool
	// RepeatContinue makes every list answer with the same continue token
	// forever.
	RepeatContinue bool
}

// Sample is the recording.
func Sample() Fixture {
	return Fixture{Token: SampleToken, Pods: items(recordedPods), Jobs: items(recordedJobs)}
}

func items(raw []byte) []map[string]any {
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		panic("kubetest: the recording is not JSON: " + err.Error())
	}
	return list.Items
}

// Server is the fake API server.
type Server struct {
	*httptest.Server
	fixture Fixture
}

// NewServer starts the fake, over TLS with its own certificate.
func NewServer(f Fixture) *Server {
	s := NewUnstartedServer(f)
	s.StartTLS()
	return s
}

// NewUnstartedServer returns the fake, not yet started, so a test can set its
// TLS configuration before it calls StartTLS.
func NewUnstartedServer(f Fixture) *Server {
	if f.PageSize == 0 {
		f.PageSize = 3
	}
	s := &Server{fixture: f}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	return s
}

// File writes content to a file in a new temporary folder and returns its path.
func File(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// CAPEM is the fake's certificate, as PEM.
func (s *Server) CAPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
}

// CAFile writes the fake's certificate to a file, as the connector's CA file.
func (s *Server) CAFile(t *testing.T) string {
	t.Helper()
	return File(t, "ca.crt", s.CAPEM())
}

// TokenFile writes a token to a file, as the connector's token file.
func TokenFile(t *testing.T, token string) string {
	t.Helper()
	return File(t, "token", []byte(token+"\n"))
}

// Certificate is a client certificate and key, as PEM, and a pool that trusts
// it, for a server that asks for one.
type Certificate struct {
	CertPEM, KeyPEM []byte
	Pool            *x509.CertPool
}

// NewCertificate makes a self-signed client certificate. It is a fake: nothing
// outside a test trusts it.
func NewCertificate(t *testing.T) Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "acme-reader"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return Certificate{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		Pool:    pool,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if s.fixture.Token != "" && r.Header.Get("Authorization") != "Bearer "+s.fixture.Token {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"kind": "Status", "status": "Failure", "reason": "Unauthorized", "code": 401})
		return
	}
	var all []map[string]any
	kind := ""
	switch r.URL.Path {
	case "/api/v1/pods":
		all, kind = s.fixture.Pods, "PodList"
	case "/apis/batch/v1/jobs":
		if s.fixture.RefuseJobs {
			writeJSON(w, http.StatusForbidden, map[string]any{"kind": "Status", "status": "Failure", "reason": "Forbidden", "code": 403})
			return
		}
		all, kind = s.fixture.Jobs, "JobList"
	default:
		writeJSON(w, http.StatusForbidden, map[string]any{"kind": "Status", "status": "Failure", "reason": "Forbidden", "code": 403})
		return
	}
	offset := 0
	if c := r.URL.Query().Get("continue"); c != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(c, "page-"))
		if err != nil || n < 0 || n > len(all) {
			writeJSON(w, http.StatusGone, map[string]any{"kind": "Status", "reason": "Expired", "code": 410})
			return
		}
		offset = n
	}
	size := s.fixture.PageSize
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 && l < size {
		size = l
	}
	end := min(offset+size, len(all))
	meta := map[string]any{"resourceVersion": "1000"}
	if s.fixture.RepeatContinue {
		meta["continue"] = "page-0"
	} else if end < len(all) {
		meta["continue"] = "page-" + strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "apiVersion": "v1", "metadata": meta, "items": all[offset:end]})
}

// Registry is a fake OCI registry holding one image, over plain HTTP, with no
// token.
type Registry struct {
	*httptest.Server
	// Digest is the image's manifest digest.
	Digest string
}

// NewRegistry serves an image whose config carries labels, at path.
func NewRegistry(path string, labels map[string]string) *Registry {
	config, _ := json.Marshal(map[string]any{"architecture": "amd64", "config": map[string]any{"Labels": labels}})
	manifest, _ := json.Marshal(map[string]any{"mediaType": "application/vnd.oci.image.manifest.v1+json", "config": map[string]any{"digest": digestOf(config)}})
	blobs := map[string][]byte{digestOf(manifest): manifest, digestOf(config): config}
	r := &Registry{Digest: digestOf(manifest)}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		d := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
		body, ok := blobs[d]
		if !ok || !strings.HasPrefix(req.URL.Path, "/v2/"+path+"/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}))
	return r
}

// Host is the registry as an image names it.
func (r *Registry) Host() string { return strings.TrimPrefix(r.URL, "http://") }

func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}
