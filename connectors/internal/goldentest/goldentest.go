// Package goldentest runs an identity connector against a golden set: what a
// vendor's API answered, recorded from a stand-in server, and the output a pass
// must make of it. Another copy of a connector runs the same sets, so the two
// copies cannot drift unseen.
package goldentest

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/schema"
)

var update = flag.Bool("update", false, "rewrite the golden sets from the stand-in servers")

// Updating reports whether this run rewrites the golden sets, as
// go test ./connectors/okta/ -run TestGolden -update does.
func Updating() bool { return *update }

// RoutedClient is a test client that sends every request, whatever its host,
// to handler: a Detect's whoami goes to a vendor's own address, which a test
// must never reach.
func RoutedClient(t testing.TB, handler http.Handler) *connector.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("routed client: %v", err)
	}
	opts := connectortest.Options()
	opts.Transport = routeTo{target: target, next: srv.Client().Transport}
	return connector.NewClient(opts)
}

// routeTo sends a request to target, keeping its path and query.
type routeTo struct {
	target *url.URL
	next   http.RoundTripper
}

func (r routeTo) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host, out.Host = r.target.Scheme, r.target.Host, ""
	return r.next.RoundTrip(out)
}

// Set is one golden set.
type Set struct {
	// Connector is the connector's id.
	Connector string `json:"connector"`
	// Now is the time the pass runs at.
	Now string `json:"now"`
	// Settings are the pass's settings. They are not secret.
	Settings map[string]string `json:"settings"`
	// CredentialForm names the credential's form. A recording checks no
	// credential, so any value of that form will do, made when the test runs.
	CredentialForm string `json:"credential_form"`
	// Endpoints are the base URL names that point at the recording's server.
	Endpoints []string                `json:"endpoints"`
	Recording connectortest.Recording `json:"recording"`
	Want      Want                    `json:"want"`
}

// Want is the output a pass must make.
type Want struct {
	Observations []schema.Observation `json:"observations"`
	Gaps         []connector.Gap      `json:"gaps"`
	Unattributed int                  `json:"unattributed"`
}

// Load reads the golden set name from fsys.
func Load(t testing.TB, fsys fs.FS, name string) Set {
	t.Helper()
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatalf("golden set %s: %v", name, err)
	}
	var set Set
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&set); err != nil {
		t.Fatalf("golden set %s: %v", name, err)
	}
	return set
}

// Run syncs c once against the set's recording, with credential, and checks
// the output: the connector output check, the version 1 form of its agent
// observations, and the set's Want.
func Run(t *testing.T, c connector.Connector, set Set, credential map[string]string) {
	t.Helper()
	info := c.Info()
	if set.Connector != info.ID {
		t.Fatalf("the golden set is %s's, not %s's", set.Connector, info.ID)
	}
	if set.Now != connectortest.Now.Format(time.RFC3339) {
		t.Fatalf("the golden set runs at %s, not at the test time", set.Now)
	}
	srv := connectortest.NewServer(t, set.Recording)
	out := pass(t, c, set, srv.URL, credential)
	check(t, info, out)
	if got, want := canonical(t, out.Observations), canonical(t, set.Want.Observations); got != want {
		t.Errorf("observations differ from the golden set\n got: %s\nwant: %s", got, want)
	}
	if got, want := canonical(t, out.SortedGaps()), canonical(t, set.Want.Gaps); got != want {
		t.Errorf("gaps differ from the golden set\n got: %s\nwant: %s", got, want)
	}
	if out.Unattributed != set.Want.Unattributed {
		t.Errorf("unattributed = %d, the golden set has %d", out.Unattributed, set.Want.Unattributed)
	}
}

// Record syncs c once against handler, a stand-in server, and writes the golden
// set to path: set's settings, credential form and endpoints, every exchange
// with the server and the output. Run it only when Updating.
func Record(t *testing.T, path string, c connector.Connector, handler http.Handler, set Set, credential map[string]string) {
	t.Helper()
	rec := &recorder{next: handler}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	out := pass(t, c, set, srv.URL, credential)
	check(t, c.Info(), out)
	set.Connector = c.Info().ID
	set.Now = connectortest.Now.Format(time.RFC3339)
	set.Recording = connectortest.Recording{Exchanges: rec.exchanges(t, srv.URL)}
	set.Want = Want{Observations: out.Observations, Gaps: out.SortedGaps(), Unattributed: out.Unattributed}
	b, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		t.Fatalf("golden set: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("golden set: %v", err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		t.Fatalf("golden set: %v", err)
	}
}

func pass(t *testing.T, c connector.Connector, set Set, base string, credential map[string]string) *connector.Output {
	t.Helper()
	in := connectortest.Input(set.Settings, credential)
	in.Endpoints = map[string]string{}
	for _, name := range set.Endpoints {
		in.Endpoints[name] = base
	}
	out, err := c.Sync(context.Background(), in)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	return out
}

// check runs the connector output check, and checks that every agent
// observation has a version 1 form, the form a reader of version 1 takes.
func check(t *testing.T, info connector.Info, out *connector.Output) {
	t.Helper()
	connectortest.Check(t, info, out)
	for i, o := range out.Observations {
		if o.Kind == schema.KindPrincipal && o.Evidence["kind"] == "oauth_grant" {
			t.Errorf("observation %d: a principal cites a grant, not the record that named the person", i)
		}
	}
	r := schema.Report{SchemaVersion: schema.Version2, Collector: "discover", ReportedAt: connectortest.Now.Format(time.RFC3339)}
	for _, o := range out.Observations {
		o.SchemaVersion, o.Collector, o.Connector = schema.Version2, "discover", info.ID
		r.Observations = append(r.Observations, o)
	}
	_, refused := schema.V1Form(&r, connectortest.Now)
	for _, ref := range refused {
		if ref.Index == schema.WholeReport {
			t.Errorf("version 1 form of the report: %s", ref.Text())
			continue
		}
		if k := r.Observations[ref.Index].Kind; k == schema.KindAgent || k == schema.KindLead {
			t.Errorf("version 1 form of observation %d: %s", ref.Index, ref.Text())
		}
	}
}

// canonical writes v as indented JSON with its maps' keys in order, nil and
// empty lists alike.
func canonical(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	var x any
	if err := json.Unmarshal(b, &x); err != nil {
		t.Fatalf("canonical: %v", err)
	}
	if x == nil {
		x = []any{}
	}
	b, err = json.MarshalIndent(x, "", "  ")
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	return string(b)
}

// keptHeaders are the response headers a connector reads.
var keptHeaders = []string{"Link", "DPoP-Nonce", "Retry-After", "WWW-Authenticate", "X-Rate-Limit-Reset"}

type recorder struct {
	next http.Handler
	mu   sync.Mutex
	list []recorded
}

type recorded struct {
	method, path, query string
	status              int
	header              http.Header
	body                []byte
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	rw := httptest.NewRecorder()
	r.next.ServeHTTP(rw, req)
	res := rw.Result()
	body := rw.Body.Bytes()
	r.mu.Lock()
	r.list = append(r.list, recorded{req.Method, req.URL.Path, req.URL.RawQuery, res.StatusCode, res.Header.Clone(), slices.Clone(body)})
	r.mu.Unlock()
	for k, vs := range res.Header {
		w.Header()[k] = vs
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(body)
}

func (r *recorder) exchanges(t testing.TB, base string) []connectortest.Exchange {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]connectortest.Exchange, 0, len(r.list))
	for _, x := range r.list {
		ex := connectortest.Exchange{Method: x.method, Path: x.path, Query: x.query, Status: x.status}
		for _, k := range keptHeaders {
			if v := x.header.Get(k); v != "" {
				if ex.Header == nil {
					ex.Header = map[string]string{}
				}
				ex.Header[k] = strings.ReplaceAll(v, base, "{{base}}")
			}
		}
		if body := strings.ReplaceAll(string(x.body), base, "{{base}}"); body != "" {
			if !json.Valid([]byte(body)) {
				t.Fatalf("%s %s answered with a body that is not JSON", x.method, x.path)
			}
			ex.Body = json.RawMessage(body)
		}
		out = append(out, ex)
	}
	return out
}
