package parts

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func TestReadCodexTOML(t *testing.T) {
	cfg, _, isReq, err := ReadCodexTOML([]byte("approval_policy = \"never\"\nsandbox_mode = \"danger-full-access\"\n"))
	if err != nil || isReq || cfg.ApprovalPolicy != "never" || cfg.SandboxMode != "danger-full-access" || !cfg.HasPolicy {
		t.Fatalf("%+v %v %v", cfg, isReq, err)
	}
	_, req, isReq, err := ReadCodexTOML([]byte("allowed_approval_policies = [\"on-request\"]\nallowed_sandbox_modes = [\"read-only\", \"workspace-write\"]\n"))
	if err != nil || !isReq || !req.HasPolicy || !reflect.DeepEqual(req.AllowedApprovals, []string{"on-request"}) || len(req.AllowedSandboxModes) != 2 {
		t.Fatalf("%+v %v", req, err)
	}
	cfg, _, _, err = ReadCodexTOML([]byte("approval_policy = { granular = {} }\n"))
	if err != nil || cfg.ApprovalPolicy != "" {
		t.Fatalf("%+v %v", cfg, err)
	}
	if _, _, _, err = ReadCodexTOML([]byte("= broken")); err == nil {
		t.Fatal("want error")
	}
}

func TestReadCodexPlist(t *testing.T) {
	b := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	cfg, req, err := ReadCodexPlist(map[string]any{
		"config_toml_base64":       b("approval_policy = \"never\"\n"),
		"requirements_toml_base64": b("allowed_approval_policies = [\"untrusted\"]\n"),
	})
	if err != nil || cfg.ApprovalPolicy != "never" || !reflect.DeepEqual(req.AllowedApprovals, []string{"untrusted"}) {
		t.Fatalf("%+v %+v %v", cfg, req, err)
	}
	if _, _, err = ReadCodexPlist(map[string]any{"config_toml_base64": "!!!"}); err == nil {
		t.Fatal("want error")
	}
	if cfg, req, err = ReadCodexPlist(map[string]any{}); err != nil || cfg.HasPolicy || req.HasPolicy {
		t.Fatal("empty")
	}
}

func TestResolveCodex(t *testing.T) {
	user := CodexConfig{ApprovalPolicy: "never", HasPolicy: true}
	if e := ResolveCodex([]CodexConfig{user}, nil); !e.ApprovalsOff || e.SandboxOff {
		t.Fatalf("%+v", e)
	}
	if e := ResolveCodex([]CodexConfig{user}, []CodexRequirements{{AllowedApprovals: []string{"on-request"}}}); e.ApprovalsOff {
		t.Fatalf("%+v", e)
	}
	managed := CodexConfig{SandboxMode: "danger-full-access", HasPolicy: true}
	if e := ResolveCodex([]CodexConfig{{}, managed}, nil); !e.SandboxOff {
		t.Fatalf("%+v", e)
	}
	// the first config that sets a value wins
	if e := ResolveCodex([]CodexConfig{{SandboxMode: "read-only"}, managed}, nil); e.SandboxOff {
		t.Fatalf("%+v", e)
	}
	if e := ResolveCodex([]CodexConfig{managed}, []CodexRequirements{{AllowedSandboxModes: []string{}}}); e.SandboxOff {
		t.Fatalf("%+v", e)
	}
}
