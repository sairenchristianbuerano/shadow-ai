package connector

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"
)

func jwtPEM(t *testing.T, blockType string, der []byte) string {
	t.Helper()
	return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
}

func jwtPKCS8(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return jwtPEM(t, "PRIVATE KEY", der)
}

func jwtDecode(t *testing.T, part string, v any) {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil || json.Unmarshal(raw, v) != nil {
		t.Fatalf("decoding %q", part)
	}
}

func jwtVerify(t *testing.T, token string, pub crypto.PublicKey) bool {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	switch k := pub.(type) {
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) == nil
	case *ecdsa.PublicKey:
		return len(sig) == 64 && ecdsa.Verify(k, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
	}
	return false
}

func TestSigningKeys(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sec1, err := x509.MarshalECPrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		text string
		pub  crypto.PublicKey
		alg  string
	}{
		{"PKCS8 RSA", jwtPKCS8(t, rsaKey), &rsaKey.PublicKey, "RS256"},
		{"PKCS8 EC", jwtPKCS8(t, ecKey), &ecKey.PublicKey, "ES256"},
		{"PKCS1 RSA", jwtPEM(t, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(rsaKey)), &rsaKey.PublicKey, "RS256"},
		{"SEC1 EC", jwtPEM(t, "EC PRIVATE KEY", sec1), &ecKey.PublicKey, "ES256"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k, err := ParsePrivateKey(c.text)
			if err != nil || k.Alg != c.alg {
				t.Fatalf("%v %v", k, err)
			}
			token, err := k.SignJWT(map[string]any{"kid": "k1"}, map[string]any{"iss": "acme"})
			if err != nil {
				t.Fatal(err)
			}
			if !jwtVerify(t, token, c.pub) {
				t.Fatal("the signature does not verify")
			}
			var header map[string]any
			jwtDecode(t, strings.Split(token, ".")[0], &header)
			if header["alg"] != c.alg || header["typ"] != "JWT" || header["kid"] != "k1" {
				t.Fatalf("header %v", header)
			}
		})
	}

	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"a short RSA key": jwtPKCS8(t, small),
		"P-384":           jwtPKCS8(t, p384),
		"not PEM":         "MIIB...",
		"empty":           "",
		"wrong block":     jwtPEM(t, "CERTIFICATE", []byte("x")),
		"bad bytes":       jwtPEM(t, "PRIVATE KEY", []byte("not a key")),
	}
	for name, text := range bad {
		if _, err := ParsePrivateKey(text); !errors.Is(err, ErrKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestErrKey_SaysNothingOfTheKey(t *testing.T) {
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	text := jwtPKCS8(t, small)
	body := strings.Join(strings.Split(strings.TrimSpace(text), "\n")[1:3], "")
	_, err = ParsePrivateKey(text)
	if !errors.Is(err, ErrKey) {
		t.Fatalf("got %v", err)
	}
	if err.Error() != ErrKey.Error() || strings.Contains(err.Error(), body) {
		t.Fatalf("the error says more than it should: %q", err)
	}
	if _, err = ParsePrivateKey(jwtPEM(t, "PRIVATE KEY", []byte("secret-bytes"))); err != ErrKey {
		t.Fatalf("a parse failure must be ErrKey itself, got %v", err)
	}
}

func TestDPoPProof(t *testing.T) {
	k, err := NewDPoPKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	proof, err := k.Proof("GET", "https://api.corp.test/v1/logs?after=x#frag", "n1", "tok", now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(proof, ".")
	var header struct {
		Typ, Alg string
		JWK      map[string]string
	}
	var claims map[string]any
	jwtDecode(t, parts[0], &header)
	jwtDecode(t, parts[1], &claims)
	if header.Typ != "dpop+jwt" || header.Alg != "ES256" || header.JWK["kty"] != "EC" || header.JWK["crv"] != "P-256" {
		t.Fatalf("header %+v", header)
	}
	sum := sha256.Sum256([]byte("tok"))
	if claims["htm"] != "GET" || claims["htu"] != "https://api.corp.test/v1/logs" || claims["nonce"] != "n1" ||
		claims["ath"] != base64.RawURLEncoding.EncodeToString(sum[:]) || claims["jti"] == "" ||
		claims["iat"] != float64(now.Unix()) {
		t.Fatalf("claims %v", claims)
	}
	x, _ := base64.RawURLEncoding.DecodeString(header.JWK["x"])
	y, _ := base64.RawURLEncoding.DecodeString(header.JWK["y"])
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	if err != nil {
		t.Fatalf("the proof's key: %v", err)
	}
	if !jwtVerify(t, proof, pub) {
		t.Fatal("the proof does not verify with its own key")
	}

	bare, err := k.Proof("POST", "https://api.corp.test/token", "", "", now)
	if err != nil {
		t.Fatal(err)
	}
	var bareClaims map[string]any
	jwtDecode(t, strings.Split(bare, ".")[1], &bareClaims)
	if _, ok := bareClaims["nonce"]; ok {
		t.Error("nonce set without one")
	}
	if _, ok := bareClaims["ath"]; ok {
		t.Error("ath set without a token")
	}
	if bareClaims["htm"] != "POST" || bareClaims["htu"] != "https://api.corp.test/token" {
		t.Errorf("claims %v", bareClaims)
	}
}

func TestNewJTI_IsRandom(t *testing.T) {
	a, b := NewJTI(), NewJTI()
	if len(a) != 32 || a == b {
		t.Fatalf("%q %q", a, b)
	}
}
