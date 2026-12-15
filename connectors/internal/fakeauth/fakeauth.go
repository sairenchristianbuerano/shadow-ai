// Package fakeauth checks what a connector signs, for the stand-in servers its
// tests run against: a JWT client assertion and a DPoP proof.
package fakeauth

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// VerifyJWT checks a compact JWT signed with RS256 or ES256 by key, and returns
// its header and claims. A nil key skips the signature check, for a stand-in
// that only wants the contents.
func VerifyJWT(token string, key crypto.PublicKey) (header, claims map[string]any, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, nil, false
	}
	if !decodePart(parts[0], &header) || !decodePart(parts[1], &claims) {
		return nil, nil, false
	}
	if key == nil {
		return header, claims, true
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, nil, false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	switch k := key.(type) {
	case *rsa.PublicKey:
		if header["alg"] != "RS256" || rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) != nil {
			return nil, nil, false
		}
	case *ecdsa.PublicKey:
		if header["alg"] != "ES256" || len(sig) != 64 ||
			!ecdsa.Verify(k, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			return nil, nil, false
		}
	default:
		return nil, nil, false
	}
	return header, claims, true
}

// VerifyDPoP checks a DPoP proof (RFC 9449) for method and rawURL, bound to
// accessToken when one is given, and returns its claims and the thumbprint of
// the key it carries. The proof must be signed by the key in its own header.
func VerifyDPoP(proof, method, rawURL, accessToken string) (claims map[string]any, thumbprint string, ok bool) {
	parts := strings.Split(proof, ".")
	if len(parts) != 3 {
		return nil, "", false
	}
	var header map[string]any
	if !decodePart(parts[0], &header) || header["typ"] != "dpop+jwt" || header["alg"] != "ES256" {
		return nil, "", false
	}
	jwk, _ := header["jwk"].(map[string]any)
	x, errX := base64.RawURLEncoding.DecodeString(fmt.Sprint(jwk["x"]))
	y, errY := base64.RawURLEncoding.DecodeString(fmt.Sprint(jwk["y"]))
	if jwk["kty"] != "EC" || jwk["crv"] != "P-256" || errX != nil || errY != nil {
		return nil, "", false
	}
	pub, err := ecdsaP256(x, y)
	if err != nil {
		return nil, "", false
	}
	_, claims, ok = VerifyJWT(proof, pub)
	if !ok || claims["htm"] != method || claims["htu"] != rawURL || claims["jti"] == nil || claims["iat"] == nil {
		return nil, "", false
	}
	if accessToken != "" {
		sum := sha256.Sum256([]byte(accessToken))
		if claims["ath"] != base64.RawURLEncoding.EncodeToString(sum[:]) {
			return nil, "", false
		}
	}
	thumb := sha256.Sum256([]byte(fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":"%s","y":"%s"}`, jwk["x"], jwk["y"])))
	return claims, base64.RawURLEncoding.EncodeToString(thumb[:]), true
}

func decodePart(part string, v any) bool {
	raw, err := base64.RawURLEncoding.DecodeString(part)
	return err == nil && json.Unmarshal(raw, v) == nil
}

// ecdsaP256 builds a P-256 public key from its two coordinates, refusing a
// point that is not on the curve.
func ecdsaP256(x, y []byte) (*ecdsa.PublicKey, error) {
	if len(x) != 32 || len(y) != 32 {
		return nil, errors.New("not a P-256 point")
	}
	if _, err := ecdh.P256().NewPublicKey(append(append([]byte{4}, x...), y...)); err != nil {
		return nil, err
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}, nil
}
