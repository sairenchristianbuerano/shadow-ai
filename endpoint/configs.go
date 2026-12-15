package endpoint

import "github.com/trustabl/shadow-ai/signatures"

// configs finds each product's config files by presence only: nothing is
// read from them.
func (s *scanner) configs() []Finding {
	var out []Finding
	for i := range s.homes {
		h := &s.homes[i]
		s.fs.Account(h.Account, h.Path)
		for pi := range s.bundle.Products {
			for _, c := range s.bundle.Products[pi].Configs {
				if len(c) == 0 || c[0] != '/' {
					continue
				}
				p := s.homePath(*h, "~"+c)
				e, err := s.fs.Stat(p)
				if err != nil || !e.Regular {
					continue
				}
				rp := reportPath(p, h)
				m, ok := s.bundle.Match(signatures.Row{Kind: signatures.RowConfig, Path: rp})
				if !ok {
					continue
				}
				out = append(out, Finding{Product: m.Product, Home: h,
					Evidence: appEvidence("file", "path", rp)})
			}
		}
	}
	return out
}
