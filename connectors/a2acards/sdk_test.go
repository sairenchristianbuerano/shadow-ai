package a2acards

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trustabl/shadow-ai/connector/connectortest"
)

// sdkRecording serves a card and key set recorded from A2A's reference Python SDK
// (a2a-sdk 1.3.0 running testdata/a2a-sdk-1.3.0/serve.py), whose card names its host
// agent.sdk.test, and returns a reader whose every dial reaches the recording.
func sdkRecording(t *testing.T, dir string, edit func([]byte) []byte) *reader {
	t.Helper()
	card, err := os.ReadFile(filepath.Join("testdata", "a2a-sdk-1.3.0", dir, "agent-card.json"))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := os.ReadFile(filepath.Join("testdata", "a2a-sdk-1.3.0", dir, "jwks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		card = edit(card)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cardPath:
			_, _ = w.Write(card)
		case "/.well-known/jwks.json":
			_, _ = w.Write(keys)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	return &reader{client: connectortest.Client().WithDialer(dial), plain: true}
}

// Cards the reference SDK signed read as verified: one offering A2A 1.0 only, and one
// also offering 0.3, which the SDK serves with 0.3's fields beside the 1.0 ones it
// signed. A changed card fails.
func TestRead_TheReferenceSDKsSignedCards(t *testing.T) {
	origin := &url.URL{Scheme: "http", Host: "agent.sdk.test"}
	for _, dir := range []string{"v1-only", "with-0.3"} {
		t.Run(dir, func(t *testing.T) {
			res := sdkRecording(t, dir, nil).read(context.Background(), origin, connectortest.Now)
			o, found := res.observation, res.found
			if res.err != nil || !found {
				t.Fatalf("found %v, err %v", found, res.err)
			}
			if o.Name != "Trip booker" {
				t.Errorf("name %q", o.Name)
			}
			wants := map[string]any{
				"signature":     "verified",
				"endpoints":     []string{"http-json:agent.sdk.test", "jsonrpc:agent.sdk.test"},
				"skills":        []string{"Book a trip", "Cancel a booking"},
				"auth":          []string{"http-bearer", "oauth2"},
				"extended_card": true,
			}
			for k, want := range wants {
				if !equalValue(o.Evidence[k], want) {
					t.Errorf("%s = %v, want %v", k, o.Evidence[k], want)
				}
			}

			changed := func(b []byte) []byte { return []byte(strings.Replace(string(b), `"2.0.1"`, `"2.0.2"`, 1)) }
			res = sdkRecording(t, dir, changed).read(context.Background(), origin, connectortest.Now)
			if res.err != nil {
				t.Fatal(res.err)
			}
			o = res.observation
			if o.Evidence["signature"] != "failed" {
				t.Errorf("a changed card read as %v", o.Evidence["signature"])
			}
		})
	}
}
