package endpoint

import (
	"regexp"
	"strings"

	"github.com/trustabl/shadow-ai/signatures"
)

var extFolder = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)\.([a-z0-9][a-z0-9._-]*?)-(\d+\.\d+\.\d+[0-9A-Za-z.+-]*)$`)

var extPlatform = regexp.MustCompile(`-(universal|alpine|darwin|linux|win32|web)(-[a-z0-9]+)?$`)

// extRoots maps an editor's extension folder to the editor name.
var extRoots = []struct{ dir, ide string }{
	{"~/.vscode/extensions", "vscode"},
	{"~/.vscode-insiders/extensions", "vscode"},
	{"~/.vscode-server/extensions", "vscode"},
	{"~/.cursor/extensions", "cursor"},
	{"~/.windsurf/extensions", "windsurf"},
}

// extensions finds editor extensions in each home.
func (s *scanner) extensions() []Finding {
	var out []Finding
	for i := range s.homes {
		h := &s.homes[i]
		s.fs.Account(h.Account, h.Path)
		for _, r := range extRoots {
			for _, p := range s.glob(s.homePath(*h, r.dir)+"/*", "extensions") {
				mm := extFolder.FindStringSubmatch(strings.ToLower(appBase(p)))
				if mm == nil {
					continue
				}
				ver := extPlatform.ReplaceAllString(mm[3], "")
				id := mm[1] + "." + mm[2]
				m, ok := s.bundle.Match(signatures.Row{Kind: signatures.RowExtension, Name: id,
					Publisher: mm[1], Version: ver})
				if !ok {
					continue
				}
				v := appVersion(m, ver)
				out = append(out, Finding{Product: m.Product, Version: v, Home: h,
					Evidence: appEvidence("ide_extension", "extension", id, "publisher", mm[1],
						"version", v, "ide", r.ide)})
			}
		}
	}
	return out
}
