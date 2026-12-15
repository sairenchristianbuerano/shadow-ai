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
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"

	"github.com/trustabl/shadow-ai/connector"
)

// Client signs and sends one service's requests in one region.
type Client struct {
	HTTP   *connector.Client
	Creds  aws.CredentialsProvider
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
// signature. A refusal is an *connector.APIError.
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
		if err := c.Signer.SignHTTP(ctx, creds, req, hex.EncodeToString(sum[:]), c.Service, c.Region, time.Now().UTC()); err != nil {
			return nil, connector.Problemf(connector.CodeProviderError, "the request could not be signed")
		}
		return &connector.Request{Method: method, URL: target, API: c.API, Header: req.Header, JSON: body}, nil
	})
	if err != nil {
		return err
	}
	if out != nil && len(resp.Body) > 0 {
		return resp.JSON(out)
	}
	return nil
}
