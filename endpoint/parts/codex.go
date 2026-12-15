package parts

import (
	"encoding/base64"
	"strings"

	"github.com/trustabl/shadow-ai/endpoint/internal/tomlish"
)

// CodexConfig is what a Codex config declares. HasPolicy is true when the
// config has an approval_policy or sandbox_mode key of any shape.
type CodexConfig struct {
	ApprovalPolicy, SandboxMode string
	HasPolicy                   bool
}

// CodexRequirements is what a Codex requirements file allows. A list is nil
// when the file does not set it and non-nil (maybe empty) when it does.
type CodexRequirements struct {
	AllowedApprovals, AllowedSandboxModes []string
	HasPolicy                             bool
}

func codexConfigFrom(doc map[string]any) CodexConfig {
	var c CodexConfig
	if v, ok := doc["approval_policy"]; ok {
		c.HasPolicy = true
		c.ApprovalPolicy = str(v) // a table value (granular) reads as ""
	}
	if v, ok := doc["sandbox_mode"]; ok {
		c.HasPolicy = true
		c.SandboxMode = str(v)
	}
	return c
}

func codexReqFrom(doc map[string]any) (CodexRequirements, bool) {
	var r CodexRequirements
	found := false
	if v, ok := doc["allowed_approval_policies"].([]any); ok {
		r.AllowedApprovals = append([]string{}, stringList(v)...)
		found = true
	}
	if v, ok := doc["allowed_sandbox_modes"].([]any); ok {
		r.AllowedSandboxModes = append([]string{}, stringList(v)...)
		found = true
	}
	r.HasPolicy = found
	return r, found
}

// ReadCodexTOML reads a Codex TOML file. A file holding allowed_approval_policies
// or allowed_sandbox_modes is a requirements file.
func ReadCodexTOML(data []byte) (cfg CodexConfig, req CodexRequirements, isRequirements bool, err error) {
	doc, err := tomlish.Parse(data)
	if err != nil {
		return CodexConfig{}, CodexRequirements{}, false, err
	}
	req, isRequirements = codexReqFrom(doc)
	if isRequirements {
		return CodexConfig{}, req, true, nil
	}
	return codexConfigFrom(doc), CodexRequirements{}, false, nil
}

// ReadCodexPlist reads a managed-preferences document that holds
// config_toml_base64 and requirements_toml_base64.
func ReadCodexPlist(doc map[string]any) (cfg CodexConfig, req CodexRequirements, err error) {
	if s := str(doc["config_toml_base64"]); strings.TrimSpace(s) != "" {
		raw, derr := decodeB64(s)
		if derr != nil {
			return CodexConfig{}, CodexRequirements{}, derr
		}
		m, perr := tomlish.Parse(raw)
		if perr != nil {
			return CodexConfig{}, CodexRequirements{}, perr
		}
		cfg = codexConfigFrom(m)
	}
	if s := str(doc["requirements_toml_base64"]); strings.TrimSpace(s) != "" {
		raw, derr := decodeB64(s)
		if derr != nil {
			return CodexConfig{}, CodexRequirements{}, derr
		}
		m, perr := tomlish.Parse(raw)
		if perr != nil {
			return CodexConfig{}, CodexRequirements{}, perr
		}
		req, _ = codexReqFrom(m)
	}
	return cfg, req, nil
}

func decodeB64(s string) ([]byte, error) {
	s = strings.Join(strings.Fields(s), "")
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

// CodexEffective is the combined Codex view.
type CodexEffective struct{ ApprovalsOff, SandboxOff bool }

// ResolveCodex combines configs given in priority order: the first config
// that sets each value wins. A requirements list that exists and lacks
// "never" (or "danger-full-access") clears that flag.
func ResolveCodex(configs []CodexConfig, reqs []CodexRequirements) CodexEffective {
	var approval, sandbox string
	for _, c := range configs {
		if approval == "" {
			approval = c.ApprovalPolicy
		}
		if sandbox == "" {
			sandbox = c.SandboxMode
		}
	}
	e := CodexEffective{ApprovalsOff: approval == "never", SandboxOff: sandbox == "danger-full-access"}
	for _, r := range reqs {
		if r.AllowedApprovals != nil && !contains(r.AllowedApprovals, "never") {
			e.ApprovalsOff = false
		}
		if r.AllowedSandboxModes != nil && !contains(r.AllowedSandboxModes, "danger-full-access") {
			e.SandboxOff = false
		}
	}
	return e
}

func contains(l []string, s string) bool {
	for _, e := range l {
		if e == s {
			return true
		}
	}
	return false
}
