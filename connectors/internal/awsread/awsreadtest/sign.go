package awsreadtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

var (
	authShape      = regexp.MustCompile(`^AWS4-HMAC-SHA256 Credential=([^/]+)/\d{8}/([^/]+)/([^/]+)/aws4_request, SignedHeaders=([^,]+), Signature=([0-9a-f]{64})$`)
	signatureShape = regexp.MustCompile(`Signature=([0-9a-f]{64})`)
)

// CheckSignature recomputes a request's SigV4 signature the way AWS would,
// with the key and secret a fake expects, and says why it does not verify.
// body is the request body the fake read. It is for fakes served over plain
// HTTP, so a connector's fake checks signatures without the SDK.
func CheckSignature(r *http.Request, body []byte, keyID, secret, service, region string) error {
	m := authShape.FindStringSubmatch(r.Header.Get("Authorization"))
	if m == nil {
		return errors.New("the Authorization header is not SigV4")
	}
	if m[1] != keyID || m[2] != region || m[3] != service {
		return fmt.Errorf("the credential scope is %s/%s/%s", m[1], m[2], m[3])
	}
	when, err := time.Parse("20060102T150405Z", r.Header.Get("X-Amz-Date"))
	if err != nil {
		return errors.New("X-Amz-Date does not parse")
	}
	re, err := http.NewRequest(r.Method, "http://"+r.Host+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	for name := range strings.SplitSeq(m[4], ";") {
		if name == "host" || name == "content-length" {
			continue
		}
		re.Header.Set(name, r.Header.Get(name))
	}
	sum := sha256.Sum256(body)
	creds := aws.Credentials{AccessKeyID: keyID, SecretAccessKey: secret}
	if err := v4.NewSigner().SignHTTP(context.Background(), creds, re, hex.EncodeToString(sum[:]), service, region, when); err != nil {
		return err
	}
	if got := signatureShape.FindStringSubmatch(re.Header.Get("Authorization")); got == nil || got[1] != m[5] {
		return errors.New("the signature does not verify")
	}
	return nil
}
