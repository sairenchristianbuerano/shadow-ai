package awsread

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"

	"github.com/trustabl/shadow-ai/connector"
)

// The settings and the credential form AWS connectors take.
const (
	SettingRegions    = "regions"
	SettingRoleARN    = "role_arn"
	SettingExternalID = "external_id"
	SettingProfile    = "profile"

	FormAccessKey = "access_key"

	FieldAccessKeyID     = "access_key_id"
	FieldSecretAccessKey = "secret_access_key"
	FieldSessionToken    = "session_token"
)

// roleSessionName is the name the assumed role's session carries in the
// customer's audit trail.
const roleSessionName = "trustabl-discover"

// Auth is who a connector reads as.
type Auth struct {
	// Region is where the role is assumed and the default chain is asked.
	Region string
	// Profile names a profile of the shared config when the default chain is
	// used.
	Profile             string
	RoleARN, ExternalID string
	// AccessKeyID, SecretAccessKey and SessionToken are a key given by hand.
	// All empty means the default chain.
	AccessKeyID, SecretAccessKey, SessionToken string
	// STSEndpoint replaces STS's base URL, for a test.
	STSEndpoint string
}

// AuthFrom reads who to read as from a pass's input. The region is the first
// of the regions setting. Half a key is refused, naming the field.
func AuthFrom(in connector.Input) (Auth, error) {
	a := Auth{
		Profile:         strings.TrimSpace(in.Settings[SettingProfile]),
		RoleARN:         strings.TrimSpace(in.Settings[SettingRoleARN]),
		ExternalID:      strings.TrimSpace(in.Settings[SettingExternalID]),
		AccessKeyID:     strings.TrimSpace(in.Credential[FieldAccessKeyID]),
		SecretAccessKey: strings.TrimSpace(in.Credential[FieldSecretAccessKey]),
		SessionToken:    strings.TrimSpace(in.Credential[FieldSessionToken]),
		STSEndpoint:     in.Endpoint("sts", ""),
	}
	regions := in.List(SettingRegions)
	if len(regions) == 0 {
		return Auth{}, connector.Problemf(connector.CodeNotConnected, "the %s setting names no region", SettingRegions)
	}
	a.Region = regions[0]
	if err := checkKey(a); err != nil {
		return Auth{}, err
	}
	return a, nil
}

func checkKey(a Auth) error {
	switch {
	case a.AccessKeyID != "" && a.SecretAccessKey == "":
		return connector.Problemf(connector.CodeNotConnected, "the access key needs its %s too", FieldSecretAccessKey)
	case a.AccessKeyID == "" && a.SecretAccessKey != "":
		return connector.Problemf(connector.CodeNotConnected, "the access key needs its %s too", FieldAccessKeyID)
	case a.AccessKeyID == "" && a.SessionToken != "":
		return connector.Problemf(connector.CodeNotConnected, "a %s needs the access key it belongs to", FieldSessionToken)
	}
	return nil
}

// Credentials gives the identity's credentials.
//
// The base identity is the key when one is given, else the default chain of the
// AWS SDK, with the profile when one is named. With a role, the base identity
// assumes it. In default-chain mode without a role, the credential is first
// checked with STS GetCallerIdentity. The credentials are tried before they
// are given back, so a bad one fails here, not on the first read.
//
// Every error is a *connector.Problem that names no value. A credential the
// chain does not find or STS does not accept is CodeNotConnected. An
// AssumeRole refusal is CodeCredentialRefused.
func Credentials(ctx context.Context, a Auth) (aws.CredentialsProvider, error) {
	if err := checkKey(a); err != nil {
		return nil, err
	}
	if a.Region == "" {
		return nil, connector.Problemf(connector.CodeNotConnected, "no AWS region was named")
	}
	keyed := a.AccessKeyID != ""
	var base aws.Config
	if keyed {
		base = aws.Config{
			Region:      a.Region,
			Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(a.AccessKeyID, a.SecretAccessKey, a.SessionToken)),
			HTTPClient:  httpClient(),
		}
	} else {
		opts := []func(*config.LoadOptions) error{config.WithRegion(a.Region), config.WithHTTPClient(httpClient())}
		if a.Profile != "" {
			opts = append(opts, config.WithSharedConfigProfile(a.Profile))
		}
		var err error
		if base, err = config.LoadDefaultConfig(ctx, opts...); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, connector.Problemf(connector.CodeNotConnected, "the AWS shared config could not be loaded (is the profile there?)")
		}
		if usesCredentialProcess(base, a.Profile != "") {
			return nil, connector.Problemf(connector.CodeNotConnected,
				"the profile runs a credential_process, which is not run here; export its credentials with: aws configure export-credentials --format env")
		}
	}
	base.RetryMaxAttempts = 3
	stsClient := sts.NewFromConfig(base, func(o *sts.Options) {
		if a.STSEndpoint != "" {
			o.BaseEndpoint = aws.String(a.STSEndpoint)
		}
	})

	if !keyed {
		if _, err := base.Credentials.Retrieve(ctx); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, noCredential()
		}
	}
	if a.RoleARN != "" {
		provider := aws.NewCredentialsCache(stscreds.NewAssumeRoleProvider(stsClient, a.RoleARN, func(o *stscreds.AssumeRoleOptions) {
			o.RoleSessionName = roleSessionName
			if a.ExternalID != "" {
				o.ExternalID = aws.String(a.ExternalID)
			}
		}))
		if _, err := provider.Retrieve(ctx); err != nil {
			return nil, assumeFailure(ctx, err)
		}
		return provider, nil
	}
	if keyed {
		return base.Credentials, nil
	}
	if _, err := stsClient.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{}); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, noCredential()
	}
	return base.Credentials, nil
}

func noCredential() error {
	return connector.Problemf(connector.CodeNotConnected, "no AWS credential the default chain found was accepted")
}

func assumeFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var api smithy.APIError
	var resp interface{ HTTPStatusCode() int }
	if errors.As(err, &api) || errors.As(err, &resp) {
		return connector.Problemf(connector.CodeCredentialRefused, "AWS refused to let the identity assume the role")
	}
	return connector.Problemf(connector.CodeUnreachable, "AWS could not be reached to assume the role")
}

// usesCredentialProcess reports whether the chain would run a credential_process:
// the profile in use, or one it names as its source, holds one. An environment
// key, or a web identity, wins over the profile unless a profile was named
// outright, so then no process runs.
func usesCredentialProcess(cfg aws.Config, profileNamed bool) bool {
	var shared *config.SharedConfig
	envWins := false
	for _, s := range cfg.ConfigSources {
		switch c := s.(type) {
		case config.EnvConfig:
			envWins = envWins || c.Credentials.HasKeys() || c.WebIdentityTokenFilePath != ""
		case *config.EnvConfig:
			envWins = envWins || c.Credentials.HasKeys() || c.WebIdentityTokenFilePath != ""
		case config.SharedConfig:
			if shared == nil {
				cp := c
				shared = &cp
			}
		case *config.SharedConfig:
			if shared == nil {
				shared = c
			}
		}
	}
	if envWins && !profileNamed {
		return false
	}
	for depth := 0; shared != nil && depth < 16; depth++ {
		if shared.CredentialProcess != "" {
			return true
		}
		shared = shared.Source
	}
	return false
}

// httpClient is the client the SDK sends with: it follows no redirect, since
// every request is signed for the host it names, and it is bounded.
func httpClient() *http.Client {
	return &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
