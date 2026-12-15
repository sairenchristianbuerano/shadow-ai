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
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"time"
)

// Some providers ask for a signed token in place of a shared secret. This file
// holds the two kinds. A client assertion is signed with the customer's private
// key. A DPoP proof is signed with a key made for one pass.

// ErrKey means a private key could not be read. It never says more, because
// what it would say is part of the key.
var ErrKey = errors.New("the private key is not an RSA or P-256 key in PEM")

// SigningKey is a private key a connector signs with.
type SigningKey struct {
	key crypto.Signer
	// Alg is the JWS algorithm the key signs with: RS256 or ES256.
	Alg string
}

// ParsePrivateKey reads a PEM private key: PKCS #8, PKCS #1 RSA, or SEC 1 EC on
// P-256. It reads the first PEM block and refuses anything else. An RSA key
// must have at least 2048 bits.
func ParsePrivateKey(pemText string) (*SigningKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, ErrKey
	}
	var key any
	var err error
	switch block.Type {
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	default:
		return nil, ErrKey
	}
	if err != nil {
		return nil, ErrKey
	}
	switch k := key.(type) {
	case *rsa.PrivateKey:
		if k.N.BitLen() < 2048 {
			return nil, ErrKey
		}
		return &SigningKey{key: k, Alg: "RS256"}, nil
	case *ecdsa.PrivateKey:
		if k.Curve != elliptic.P256() {
			return nil, ErrKey
		}
		return &SigningKey{key: k, Alg: "ES256"}, nil
	}
	return nil, ErrKey
}

// SignJWT signs a token with the given header and claims. The header starts
// with the key's alg and typ JWT; entries in header replace them.
func (k *SigningKey) SignJWT(header, claims map[string]any) (string, error) {
	h := map[string]any{"alg": k.Alg, "typ": "JWT"}
	for name, v := range header {
		h[name] = v
	}
	return jwtSign(k.key, k.Alg, h, claims)
}

func jwtSign(key crypto.Signer, alg string, header, claims map[string]any) (string, error) {
	hj, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	cj, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	input := jwtEncode(hj) + "." + jwtEncode(cj)
	sum := sha256.Sum256([]byte(input))
	var sig []byte
	switch alg {
	case "RS256":
		sig, err = rsa.SignPKCS1v15(rand.Reader, key.(*rsa.PrivateKey), crypto.SHA256, sum[:])
	case "ES256":
		var r, s *big.Int
		r, s, err = ecdsa.Sign(rand.Reader, key.(*ecdsa.PrivateKey), sum[:])
		if err == nil {
			sig = make([]byte, 64)
			r.FillBytes(sig[:32])
			s.FillBytes(sig[32:])
		}
	default:
		return "", errors.New("unsupported algorithm")
	}
	if err != nil {
		return "", err
	}
	return input + "." + jwtEncode(sig), nil
}

func jwtEncode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// NewJTI returns a random token id, so a provider can refuse a replayed token.
func NewJTI() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// DPoPKey is the key a pass proves possession with (RFC 9449). It is made for
// the pass and thrown away with it.
type DPoPKey struct {
	key *ecdsa.PrivateKey
	jwk map[string]string
}

// NewDPoPKey makes a P-256 key.
func NewDPoPKey() (*DPoPKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	raw := pub.Bytes() // 0x04, then X, then Y
	return &DPoPKey{key: key, jwk: map[string]string{
		"kty": "EC", "crv": "P-256",
		"x": jwtEncode(raw[1:33]), "y": jwtEncode(raw[33:65]),
	}}, nil
}

// Proof makes a DPoP proof for one request. It takes the request's method and
// URL (the query and fragment are dropped), the server's nonce if it gave one,
// and the access token the request carries, if any.
func (k *DPoPKey) Proof(method, rawURL, nonce, accessToken string, now time.Time) (string, error) {
	htu := rawURL
	if i := strings.IndexAny(htu, "?#"); i >= 0 {
		htu = htu[:i]
	}
	claims := map[string]any{"htm": method, "htu": htu, "iat": now.Unix(), "jti": NewJTI()}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	if accessToken != "" {
		sum := sha256.Sum256([]byte(accessToken))
		claims["ath"] = jwtEncode(sum[:])
	}
	return jwtSign(k.key, "ES256", map[string]any{"typ": "dpop+jwt", "alg": "ES256", "jwk": k.jwk}, claims)
}
