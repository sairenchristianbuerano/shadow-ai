// Package awsreadtest holds what tests of AWS connectors use: an STS stand-in
// and a way to keep the AWS SDK from reading the real machine.
package awsreadtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Paths are the empty files Isolate points the SDK at.
type Paths struct {
	Config, Credentials string
}

// Isolate keeps a test from reaching the network or the real home folder. It
// points AWS_CONFIG_FILE and AWS_SHARED_CREDENTIALS_FILE at empty temp files,
// clears every other AWS_ variable the default chain reads, and turns the
// instance metadata service off. A test that calls it cannot be parallel.
func Isolate(t *testing.T) Paths {
	t.Helper()
	for _, kv := range os.Environ() {
		if name, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(strings.ToUpper(name), "AWS_") {
			t.Setenv(name, "")
		}
	}
	for _, name := range []string{
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_DEFAULT_PROFILE",
		"AWS_REGION", "AWS_DEFAULT_REGION", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_ROLE_SESSION_NAME",
		"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI",
		"AWS_CONTAINER_AUTHORIZATION_TOKEN", "AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE",
		"AWS_ENDPOINT_URL", "AWS_ENDPOINT_URL_STS", "AWS_IGNORE_CONFIGURED_ENDPOINT_URLS",
		"AWS_STS_REGIONAL_ENDPOINTS", "AWS_CA_BUNDLE", "AWS_SDK_LOAD_CONFIG", "AWS_USE_FIPS_ENDPOINT",
		"AWS_USE_DUALSTACK_ENDPOINT", "AWS_EC2_METADATA_SERVICE_ENDPOINT", "AWS_SESSION_EXPIRATION",
	} {
		t.Setenv(name, "")
	}
	dir := t.TempDir()
	p := Paths{Config: filepath.Join(dir, "config"), Credentials: filepath.Join(dir, "credentials")}
	for _, f := range []string{p.Config, p.Credentials} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatalf("writing %s: %v", filepath.Base(f), err)
		}
	}
	t.Setenv("AWS_CONFIG_FILE", p.Config)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", p.Credentials)
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	return p
}
