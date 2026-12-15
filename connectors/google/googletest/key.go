package googletest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"sync/atomic"
	"testing"
)

var keyCount atomic.Int64

// ServiceAccountKey makes a service account's JSON key file, as Google
// downloads one, around a fresh RSA 2048 key, so no key sits in the repository.
// It also returns the public key a stand-in checks assertions with. The key's
// id comes from a counter, not from chance. The file's token_uri points at a
// host that does not exist, which a connector must never follow.
func ServiceAccountKey(t testing.TB) (keyJSON string, public crypto.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("making a service account key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("making a service account key: %v", err)
	}
	raw, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "corp-test-123456",
		"private_key_id": fmt.Sprintf("%040x", keyCount.Add(1)),
		"private_key":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email":   ServiceAccount,
		"token_uri":      "https://token-uri-not-followed.invalid/token",
	})
	if err != nil {
		t.Fatalf("making a service account key: %v", err)
	}
	return string(raw), &key.PublicKey
}
