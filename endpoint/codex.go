package endpoint

import (
	"github.com/trustabl/shadow-ai/endpoint/parts"
	"github.com/trustabl/shadow-ai/signatures"
)

// codexSrc is one Codex file or plist: a config, a requirements set or both.
type codexSrc struct {
	cfg      parts.CodexConfig
	req      parts.CodexRequirements
	hasCfg   bool
	hasReq   bool
	managed  string // managed_source, "" for a user file
	evidence string
}

// readCodexFile reads one TOML file.
func (s *scanner) readCodexFile(fp, class, managed, evidence string) (codexSrc, readState) {
	data, st := s.readBytes(fp, class)
	if st != readOK {
		return codexSrc{}, st
	}
	cfg, req, isReq, err := parts.ReadCodexTOML(data)
	if err != nil {
		s.fs.Count(GapUnparsed, 1)
		return codexSrc{}, readFailed
	}
	return codexSrc{cfg: cfg, req: req, hasCfg: !isReq && cfg.HasPolicy, hasReq: isReq,
		managed: managed, evidence: evidence}, readOK
}

// codexMachine reads the managed Codex sources in layout order.
func (s *scanner) codexMachine(p *signatures.Product) (srcs []codexSrc, ok bool) {
	ok = true
	s.fs.Account("", "")
	for _, l := range s.layouts(p, "settings", "managed") {
		switch {
		case l.Kind == "file":
			fp := s.machinePath(l.Path)
			src, st := s.readCodexFile(fp, classManaged, l.ManagedSource, reportPath(fp, nil))
			switch st {
			case readOK:
				srcs = append(srcs, src)
			case readFailed:
				ok = false
			}
		case l.Kind == "plist" && l.Domain != "":
			fp := managedPrefs + l.Domain + ".plist"
			doc, st := s.plistDoc(fp, classManaged)
			switch st {
			case readOK:
				cfg, req, err := parts.ReadCodexPlist(doc)
				if err != nil {
					s.fs.Count(GapUnparsed, 1)
					ok = false
					continue
				}
				srcs = append(srcs, codexSrc{cfg: cfg, req: req, hasCfg: cfg.HasPolicy, hasReq: req.HasPolicy,
					managed: l.ManagedSource, evidence: fp})
			case readFailed:
				ok = false
			}
		}
	}
	return srcs, ok
}

func (s *scanner) codexParts(p *signatures.Product, out *agentOut) {
	machine, machineOK := s.codexMachine(p)
	for _, m := range machine {
		s.codexSourceParts(p, nil, m, "managed", out)
	}
	cfgs, reqs := codexLists(nil, machine)
	eff := parts.ResolveCodex(cfgs, reqs)
	out.setups = append(out.setups, Setup{Client: p.ID, Home: nil, Codex: &eff, ManagedRead: machineOK})

	for i := range s.homes {
		h := &s.homes[i]
		s.fs.Account(h.Account, h.Path)
		var user []codexSrc
		for _, l := range s.layouts(p, "settings", "user") {
			fp := s.homePath(*h, l.Path)
			if src, st := s.readCodexFile(fp, classConfig, "", reportPath(fp, h)); st == readOK {
				user = append(user, src)
			}
		}
		for _, u := range user {
			s.codexSourceParts(p, h, u, "user", out)
		}
		cfgs, reqs := codexLists(user, machine)
		heff := parts.ResolveCodex(cfgs, reqs)
		out.setups = append(out.setups, Setup{Client: p.ID, Home: h, Codex: &heff, ManagedRead: machineOK})
	}
}

// codexLists builds the lists ResolveCodex takes: the user's configs first,
// then the managed ones in layout order. A requirements file in a user's
// home is never a restriction, so only managed requirements are passed.
func codexLists(user, machine []codexSrc) ([]parts.CodexConfig, []parts.CodexRequirements) {
	var cfgs []parts.CodexConfig
	var reqs []parts.CodexRequirements
	for _, u := range user {
		if u.hasCfg {
			cfgs = append(cfgs, u.cfg)
		}
	}
	for _, m := range machine {
		if m.hasCfg {
			cfgs = append(cfgs, m.cfg)
		}
		if m.hasReq {
			reqs = append(reqs, m.req)
		}
	}
	return cfgs, reqs
}

// codexSourceParts emits a config part and a requirements part for a source.
func (s *scanner) codexSourceParts(p *signatures.Product, h *Home, src codexSrc, scope string, out *agentOut) {
	emit := func(name string, flags []string) {
		a := newAttrs(p.ID, "settings", scope, name)
		if scope == "managed" && src.managed != "" {
			a["managed_source"] = src.managed
		}
		if len(flags) > 0 {
			a["flags"] = flags
		}
		out.parts = append(out.parts, Part{Client: p.ID, Home: h, Evidence: src.evidence, Attrs: a})
	}
	if src.hasCfg {
		var flags []string
		if src.cfg.ApprovalPolicy == "never" {
			flags = append(flags, "approvals_off")
		}
		if src.cfg.SandboxMode == "danger-full-access" {
			flags = append(flags, "sandbox_off")
		}
		emit("config", flags)
	}
	if src.hasReq {
		emit("requirements", nil)
	}
}
