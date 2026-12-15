package state

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var (
	sigKey      = "sig:claude-code@dev_0123456789abcdef"
	platformKey = "platform:copilot-studio:cr123_supportAgent"
	oauthKey    = "oauth:0oa19bntll839dKi6698:dana@corp.test"
	entraKey    = "entra-app:00001111-aaaa-2222-bbbb-3333cccc4444"
	resourceKey = "resource:github:repo-7731"
	serialKey   = "device-serial:" + strings.Repeat("cd", 32)
	uuidKey     = "device-uuid:" + strings.Repeat("ef", 32)
	mdmKey      = "device-mdm:jamf:1234"
)

func toolKey(n int) string {
	return fmt.Sprintf("sig:tool-%d@dev_0123456789abcdef", n)
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertEqual(t *testing.T, want, got any, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: want %#v, got %#v", fmt.Sprint(msg...), want, got)
	}
}

func assertTime(t *testing.T, want, got time.Time, msg ...any) {
	t.Helper()
	if !want.Equal(got) {
		t.Errorf("%s: want %s, got %s", fmt.Sprint(msg...), want.Format(time.RFC3339), got.Format(time.RFC3339))
	}
}

// day is 2026-12-01T09:00:00Z plus n days.
func day(n int) time.Time {
	return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).AddDate(0, 0, n)
}

func rec(keys ...string) Record {
	return Record{Keys: keys}
}
