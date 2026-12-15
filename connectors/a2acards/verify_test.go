package a2acards

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
	"testing"
)

// RS256 and EdDSA keys read from their JWKs and check their own signatures only; a
// key never checks a signature of another algorithm.
func TestVerifySignature_RS256AndEdDSA(t *testing.T) {
	input := []byte("protected.payload")
	b64 := base64.RawURLEncoding.EncodeToString
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	must(err)
	rsaKey, err := jwk{Kty: "RSA", N: b64(rk.N.Bytes()), E: b64(big.NewInt(int64(rk.E)).Bytes())}.public()
	must(err)
	sum := sha256.Sum256(input)
	rsaSig, err := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA256, sum[:])
	must(err)
	if !verifySignature("RS256", rsaKey, input, rsaSig) {
		t.Error("a good RS256 signature failed")
	}
	if verifySignature("RS256", rsaKey, []byte("protected.other"), rsaSig) {
		t.Error("an RS256 signature held for other input")
	}
	if verifySignature("ES256", rsaKey, input, rsaSig) {
		t.Error("an RSA key checked an ES256 signature")
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	must(err)
	edKey, err := jwk{Kty: "OKP", Crv: "Ed25519", X: b64(pub)}.public()
	must(err)
	edSig := ed25519.Sign(priv, input)
	if !verifySignature("EdDSA", edKey, input, edSig) {
		t.Error("a good EdDSA signature failed")
	}
	if verifySignature("RS256", edKey, input, edSig) {
		t.Error("an Ed25519 key checked an RS256 signature")
	}
	if verifySignature("none", edKey, input, nil) {
		t.Error("alg none held")
	}

	small, err := rsa.GenerateKey(rand.Reader, 1024)
	must(err)
	if _, err = (jwk{Kty: "RSA", N: b64(small.N.Bytes()), E: b64(big.NewInt(int64(small.E)).Bytes())}).public(); err == nil {
		t.Error("an RSA key under 2048 bits was accepted")
	}
}
