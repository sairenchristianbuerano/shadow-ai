package cli

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Set by the linker in release builds:
//
//	-X github.com/trustabl/shadow-ai/cli.version=...
//	-X github.com/trustabl/shadow-ai/cli.commit=...
//	-X github.com/trustabl/shadow-ai/cli.date=...
var (
	version string
	commit  string
	date    string
)

type buildInfo struct {
	Version string
	Commit  string
	Date    string
}

// clean trims a value and folds any white space inside it, line breaks
// included, into single spaces. A blank value becomes empty, and no value
// can add a line to the output.
func clean(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// resolveBuildInfo picks each value from the linker first, then from the Go
// build information, then falls back to a fixed placeholder, so no field is
// ever empty.
func resolveBuildInfo(ldVersion, ldCommit, ldDate string, read func() (*debug.BuildInfo, bool)) buildInfo {
	v, c, d := clean(ldVersion), clean(ldCommit), clean(ldDate)

	if bi, ok := read(); ok && bi != nil {
		if mod := clean(bi.Main.Version); v == "" && mod != "" && mod != "(devel)" {
			v = mod
		}
		var revision, modified, vcsTime string
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = clean(s.Value)
			case "vcs.modified":
				modified = clean(s.Value)
			case "vcs.time":
				vcsTime = clean(s.Value)
			}
		}
		if c == "" && revision != "" {
			c = revision
			if modified == "true" {
				c += "-dirty"
			}
		}
		if d == "" {
			d = vcsTime
		}
	}

	if len(v) > 1 && v[0] == 'v' && v[1] >= '0' && v[1] <= '9' {
		v = v[1:]
	}
	if v == "" {
		v = "dev"
	}
	if c == "" {
		c = "unknown"
	}
	if d == "" {
		d = "unknown"
	}
	return buildInfo{Version: v, Commit: c, Date: d}
}

func currentBuildInfo() buildInfo {
	return resolveBuildInfo(version, commit, date, debug.ReadBuildInfo)
}

func (b buildInfo) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Trustabl Discover %s\n", b.Version)
	fmt.Fprintf(&sb, "commit: %s\n", b.Commit)
	fmt.Fprintf(&sb, "built:  %s\n", b.Date)
	return sb.String()
}
