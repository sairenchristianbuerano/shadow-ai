package endpoint

import (
	"regexp"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

var procToken = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._:/@+-]{0,127}$`)

// processes matches running processes by name and program path. Command
// lines and environments are never read.
func (s *scanner) processes() []Finding {
	if s.env.Processes == nil {
		return nil
	}
	list, err := s.env.Processes()
	if err != nil {
		s.fs.Count(schema.GapReadDenied("processes"), 1)
	}
	var out []Finding
	seen := map[string]bool{}
	for _, pr := range list {
		name := pr.Name
		if name == "" && pr.Path != "" {
			name = appBase(pr.Path)
		}
		if !procToken.MatchString(name) {
			continue
		}
		var h *Home
		rp := ""
		if pr.Path != "" {
			h = s.homeOf(pr.Path)
			rp = reportPath(pr.Path, h)
		}
		m, ok := s.bundle.Match(signatures.Row{Kind: signatures.RowProcess, Name: name, Path: rp})
		if !ok {
			continue
		}
		ver := appVersion(m, "")
		key := m.Product.ID + "\x00" + name + "\x00" + rp
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Finding{Product: m.Product, Version: ver, Home: h,
			Evidence: appEvidence("process", "process", name, "path", rp, "version", ver)})
	}
	return out
}
