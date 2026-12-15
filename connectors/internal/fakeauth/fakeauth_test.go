package fakeauth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
)

func signingKey(t *testing.T, key crypto.Signer) *connector.SigningKey {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	sk, err := connector.ParsePrivateKey(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	return sk
}

func TestVerifyJWT(t *testing.T) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		priv crypto.Signer
		pub  crypto.PublicKey
		wrng crypto.PublicKey
	}{
		{"ES256", ec, &ec.PublicKey, &other.PublicKey},
		{"RS256", rk, &rk.PublicKey, &ec.PublicKey},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sk := signingKey(t, c.priv)
			if sk.Alg != c.name {
				t.Fatalf("alg = %s, want %s", sk.Alg, c.name)
			}
			token, err := sk.SignJWT(map[string]any{"alg": sk.Alg, "typ": "JWT"}, map[string]any{"iss": "acme"})
			if err != nil {
				t.Fatal(err)
			}
			header, claims, ok := VerifyJWT(token, c.pub)
			if !ok || header["alg"] != c.name || claims["iss"] != "acme" {
				t.Fatalf("VerifyJWT = %v %v %v", header, claims, ok)
			}
			if _, _, ok := VerifyJWT(token, nil); !ok {
				t.Error("a nil key should skip the signature check")
			}
			if _, _, ok := VerifyJWT(token, c.wrng); ok {
				t.Error("a token was taken under the wrong key")
			}
			parts := strings.Split(token, ".")
			tampered := parts[0] + "." + parts[1][:len(parts[1])-2] + "AA." + parts[2]
			if _, _, ok := VerifyJWT(tampered, c.pub); ok {
				t.Error("a tampered token was taken")
			}
			if _, _, ok := VerifyJWT("not.a.token", c.pub); ok {
				t.Error("garbage was taken")
			}
			if _, _, ok := VerifyJWT("one.two", c.pub); ok {
				t.Error("two parts were taken")
			}
		})
	}
}

func TestVerifyDPoP(t *testing.T) {
	key, err := connector.NewDPoPKey()
	if err != nil {
		t.Fatal(err)
	}
	const url, token = "https://acme.test/api/v1/apps", "fake-token-1"
	proof, err := key.Proof("GET", url, "", token, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	claims, thumb, ok := VerifyDPoP(proof, "GET", url, token)
	if !ok || thumb == "" || claims["htm"] != "GET" {
		t.Fatalf("VerifyDPoP = %v %q %v", claims, thumb, ok)
	}
	if _, _, ok := VerifyDPoP(proof, "GET", url, ""); !ok {
		t.Error("a proof with no token to bind should pass")
	}
	for name, args := range map[string][3]string{
		"method": {"POST", url, token},
		"url":    {"GET", "https://acme.test/other", token},
		"token":  {"GET", url, "fake-token-2"},
	} {
		if _, _, ok := VerifyDPoP(proof, args[0], args[1], args[2]); ok {
			t.Errorf("a proof was taken for another %s", name)
		}
	}
	second, err := key.Proof("GET", url, "", token, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, thumb2, ok := VerifyDPoP(second, "GET", url, token); !ok || thumb2 != thumb {
		t.Error("the same key should give the same thumbprint")
	}
	if _, _, ok := VerifyDPoP("a.b.c", "GET", url, token); ok {
		t.Error("garbage was taken")
	}
}
