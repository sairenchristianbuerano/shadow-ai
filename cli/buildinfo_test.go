package cli

import (
	"runtime/debug"
	"testing"
)

func fakeInfo(version string, settings map[string]string) func() (*debug.BuildInfo, bool) {
	return func() (*debug.BuildInfo, bool) {
		bi := &debug.BuildInfo{Main: debug.Module{Version: version}}
		for k, v := range settings {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: k, Value: v})
		}
		return bi, true
	}
}

func noInfo() (*debug.BuildInfo, bool) { return nil, false }

func TestResolveBuildInfo(t *testing.T) {
	tests := []struct {
		name                  string
		ldVersion, ldCommit   string
		ldDate                string
		read                  func() (*debug.BuildInfo, bool)
		wantVersion, wantComm string
		wantDate              string
	}{
		{
			name:      "release build",
			ldVersion: "0.1.0", ldCommit: "abc123", ldDate: "2026-12-11T00:00:00Z",
			read:        fakeInfo("v9.9.9", map[string]string{"vcs.revision": "zzz"}),
			wantVersion: "0.1.0", wantComm: "abc123", wantDate: "2026-12-11T00:00:00Z",
		},
		{
			name: "go install",
			read: fakeInfo("v0.2.0", map[string]string{
				"vcs.revision": "deadbeef", "vcs.time": "2026-01-02T03:04:05Z",
			}),
			wantVersion: "0.2.0", wantComm: "deadbeef", wantDate: "2026-01-02T03:04:05Z",
		},
		{
			name: "local build, modified tree",
			read: fakeInfo("(devel)", map[string]string{
				"vcs.revision": "deadbeef", "vcs.modified": "true",
			}),
			wantVersion: "dev", wantComm: "deadbeef-dirty", wantDate: "unknown",
		},
		{
			name:        "no build info",
			read:        noInfo,
			wantVersion: "dev", wantComm: "unknown", wantDate: "unknown",
		},
		{
			name:        "leading v",
			ldVersion:   "v1.2.3",
			read:        noInfo,
			wantVersion: "1.2.3", wantComm: "unknown", wantDate: "unknown",
		},
		{
			name:        "v that is not a version",
			ldVersion:   "vnext",
			read:        noInfo,
			wantVersion: "vnext", wantComm: "unknown", wantDate: "unknown",
		},
		{
			name: "pseudo-version from a local build",
			read: fakeInfo("v0.0.0-20261210010341-2775705c55a1+dirty", map[string]string{
				"vcs.revision": "2775705c55a1", "vcs.modified": "true", "vcs.time": "2026-12-10T01:03:41Z",
			}),
			wantVersion: "0.0.0-20261210010341-2775705c55a1+dirty", wantComm: "2775705c55a1-dirty",
			wantDate: "2026-12-10T01:03:41Z",
		},
		{
			name:      "blank linker values fall through",
			ldVersion: "  ", ldCommit: "\t", ldDate: " \n",
			read:        noInfo,
			wantVersion: "dev", wantComm: "unknown", wantDate: "unknown",
		},
		{
			name:      "line breaks never reach the output",
			ldVersion: "1.0\n2", ldCommit: " abc \n", ldDate: "2026-01-01T00:00:00Z\n",
			read:        noInfo,
			wantVersion: "1.0 2", wantComm: "abc", wantDate: "2026-01-01T00:00:00Z",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveBuildInfo(tt.ldVersion, tt.ldCommit, tt.ldDate, tt.read)
			want := buildInfo{Version: tt.wantVersion, Commit: tt.wantComm, Date: tt.wantDate}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestBuildInfoString(t *testing.T) {
	got := buildInfo{"1.2.3", "abc", "2026-01-01T00:00:00Z"}.String()
	want := "Trustabl Discover 1.2.3\ncommit: abc\nbuilt:  2026-01-01T00:00:00Z\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
