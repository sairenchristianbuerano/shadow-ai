// Package a2atest is a fake A2A host for the a2a-cards connector's tests: an Agent Card in A2A 1.0's shape, signed as A2A signs
// one, with the key set that verifies it on the same host. Nothing here is a real agent.
package a2atest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/trustabl/shadow-ai/connectors/a2acards/jcs"
)

// The paths the fake serves.
const (
	CardPath = "/.well-known/agent-card.json"
	KeysPath = "/.well-known/jwks.json"
)

// Signer signs cards as A2A does (8.4) with one ES256 key.
type Signer struct {
	key *ecdsa.PrivateKey
	kid string
}

// NewSigner makes a signer with a fresh P-256 key.
func NewSigner() (*Signer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Signer{key: key, kid: "key-1"}, nil
}

// KeySet is the signer's public key as a JWK set.
func (s *Signer) KeySet() ([]byte, error) {
	pub, err := s.key.PublicKey.Bytes() // 4, then X, then Y
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"keys": []any{map[string]any{"kty": "EC", "crv": "P-256", "kid": s.kid,
		"x": base64.RawURLEncoding.EncodeToString(pub[1:33]), "y": base64.RawURLEncoding.EncodeToString(pub[33:])}}})
}

// Sign signs card as A2A's reference SDK does, over its RFC 8785 form without
// signatures or empty values, naming the key set at jku, and puts the signature on it
// in place of any it had.
func (s *Signer) Sign(card map[string]any, jku string) error {
	delete(card, "signatures")
	raw, err := json.Marshal(card)
	if err != nil {
		return err
	}
	payload, err := jcs.CardPayload(raw)
	if err != nil {
		return err
	}
	header, err := json.Marshal(map[string]string{"alg": "ES256", "typ": "JOSE", "kid": s.kid, "jku": jku})
	if err != nil {
		return err
	}
	protected := base64.RawURLEncoding.EncodeToString(header)
	sum := sha256.Sum256([]byte(protected + "." + base64.RawURLEncoding.EncodeToString(payload)))
	r, sv, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return err
	}
	sig := append(r.FillBytes(make([]byte, 32)), sv.FillBytes(make([]byte, 32))...)
	card["signatures"] = []any{map[string]any{"protected": protected, "signature": base64.RawURLEncoding.EncodeToString(sig)}}
	return nil
}

// Sample is a card for an agent served at base: one JSON-RPC interface with a path and
// query, OAuth 2.0, an extended card offered, and a skill whose example (a person's
// words) a connector must not keep.
func Sample(base string) map[string]any {
	return map[string]any{
		"name": "Route planner", "description": "Plans routes.", "version": "1.2.0",
		"provider":            map[string]any{"organization": "Acme", "url": "https://acme.example"},
		"supportedInterfaces": []any{map[string]any{"url": base + "/a2a/v1?tenant=x", "protocolBinding": "JSONRPC", "protocolVersion": "1.0"}},
		"capabilities":        map[string]any{"streaming": true, "extendedAgentCard": true},
		"securitySchemes":     map[string]any{"corp": map[string]any{"oauth2SecurityScheme": map[string]any{"flows": map[string]any{}}}},
		"defaultInputModes":   []any{"text/plain"},
		"defaultOutputModes":  []any{"text/plain"},
		"skills": []any{map[string]any{"id": "route", "name": "Plan a route", "description": "Plans one.", "tags": []any{"maps"},
			"examples": []any{"from my home address to the office"}}},
	}
}

// Handler serves the sample card, signed by s and naming the host each request reached,
// and s's key set beside it.
func Handler(s *Signer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		var body []byte
		var err error
		switch r.URL.Path {
		case CardPath:
			card := Sample(base)
			if err = s.Sign(card, base+KeysPath); err == nil {
				body, err = json.Marshal(card)
			}
		case KeysPath:
			body, err = s.KeySet()
		default:
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}
