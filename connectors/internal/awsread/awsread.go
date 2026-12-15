// Package awsread is how the connectors that read AWS sign their requests:
// Signature Version 4 through the shared client, as a read-only identity of
// the customer's. The identity is an access key, or the default credential
// chain of the AWS SDK, and may assume a role on top of either.
package awsread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"

	"github.com/trustabl/shadow-ai/connector"
)

// Client signs and sends one service's requests in one region.
type Client struct {
	HTTP  *connector.Client
	Creds aws.CredentialsProvider
	// Signer signs every try. Nil signs each request with a new SigV4 signer,
	// so a connector never needs the SDK itself, and a signing key derived for
	// one credential is never reused for another that shares its key id.
	Signer *v4.Signer
	// Service is the name AWS's service model signs it for.
	Service string
	Region  string
	// API names the request budget the requests count against.
	API  string
	Base *url.URL
}

// Do sends one request and decodes the answer into out. body may be nil and
// out may be nil. header adds to the request's. Every try is signed afresh,
// so a request the client sends again after AWS throttles it carries a new
// signature. A refusal is an *connector.APIError whose Code is the error type
// AWS named. A refused credential, a missing permission and throttling also
// carry the matching *connector.Problem, so the pass reads as what AWS said
// and not as its status alone (AWS answers a bad key with a 400 or a 403).
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body []byte, header http.Header, out any) error {
	u := *c.Base
	u.Path = c.Base.Path + path
	u.RawPath = ""
	u.RawQuery = query.Encode()
	target := u.String()
	resp, err := c.HTTP.Do(ctx, func() (*connector.Request, error) {
		creds, err := c.Creds.Retrieve(ctx)
		if err != nil {
			return nil, connector.Problemf(connector.CodeCredentialRefused, "AWS gave no credential to sign the request with")
		}
		h := header.Clone()
		if h == nil {
			h = http.Header{}
		}
		if body != nil && h.Get("Content-Type") == "" {
			h.Set("Content-Type", "application/json")
		}
		var reader *bytes.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		} else {
			reader = bytes.NewReader(nil)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, reader)
		if err != nil {
			return nil, connector.Problemf(connector.CodeUnreachable, "the request could not be made")
		}
		req.Header = h
		sum := sha256.Sum256(body)
		signer := c.Signer
		if signer == nil {
			signer = v4.NewSigner()
		}
		if err := signer.SignHTTP(ctx, creds, req, hex.EncodeToString(sum[:]), c.Service, c.Region, time.Now().UTC()); err != nil {
			return nil, connector.Problemf(connector.CodeProviderError, "the request could not be signed")
		}
		return &connector.Request{Method: method, URL: target, API: c.API, Header: req.Header, JSON: body}, nil
	})
	if err != nil {
		return refusal(resp, err)
	}
	if out != nil && len(resp.Body) > 0 {
		return resp.JSON(out)
	}
	return nil
}

// The error types AWS answers with when the credential is refused, a
// permission is missing, or it is throttling. A disabled opt-in region also
// answers UnrecognizedClientException: the credential is refused there.
var (
	refusedCredential = map[string]bool{
		"UnrecognizedClientException": true, "InvalidSignatureException": true,
		"IncompleteSignature": true, "IncompleteSignatureException": true,
		"InvalidClientTokenId": true, "SignatureDoesNotMatch": true,
		"ExpiredToken": true, "ExpiredTokenException": true,
		"MissingAuthenticationToken": true, "MissingAuthenticationTokenException": true,
		"InvalidAccessKeyId": true, "AuthFailure": true,
	}
	missingPermission = map[string]bool{
		"AccessDeniedException": true, "AccessDenied": true, "UnauthorizedOperation": true,
	}
	throttled = map[string]bool{
		"ThrottlingException": true, "Throttling": true, "TooManyRequestsException": true,
		"RequestLimitExceeded": true,
	}
)

// refusal names AWS's error type on the refusal, and adds the problem it
// means when it is one of the types above.
func refusal(resp *connector.Response, err error) error {
	var ae *connector.APIError
	if !errors.As(err, &ae) {
		return err
	}
	kind := errorType(resp)
	if kind == "" {
		return err
	}
	if ae.Code == "" {
		ae.Code = kind
	}
	var code string
	switch {
	case refusedCredential[kind]:
		code = connector.CodeCredentialRefused
	case missingPermission[kind]:
		code = connector.CodeMissingPermission
	case throttled[kind]:
		code = connector.CodeRateLimited
	default:
		return err
	}
	return fmt.Errorf("%w: %w", connector.Problemf(code, "AWS refused the request: %s", kind), err)
}

// errorType is the error type of an AWS refusal: the X-Amzn-ErrorType header,
// or the __type or code field of a JSON body, without its namespace
// ("com.amazonaws.ecs#") or what follows a colon. It is kept only if it looks
// like a code.
func errorType(resp *connector.Response) string {
	if resp == nil {
		return ""
	}
	kind := resp.Header.Get("X-Amzn-ErrorType")
	if kind == "" {
		var body struct {
			Type string `json:"__type"`
			Code string `json:"code"`
		}
		if json.Unmarshal(resp.Body, &body) == nil {
			kind = body.Type
			if kind == "" {
				kind = body.Code
			}
		}
	}
	if i := strings.IndexByte(kind, ':'); i >= 0 {
		kind = kind[:i]
	}
	if i := strings.LastIndexByte(kind, '#'); i >= 0 {
		kind = kind[i+1:]
	}
	return connector.SafeCode(strings.TrimSpace(kind))
}
