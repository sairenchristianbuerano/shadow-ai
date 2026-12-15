package correlate

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
	"github.com/trustabl/shadow-ai/state"
)

var testAt = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func embedded(t *testing.T) *signatures.Bundle {
	t.Helper()
	b, err := signatures.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func hexOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// serialKey is the device-serial key of a raw serial, or "" for an empty one.
func serialKey(raw string) string {
	v := strings.ToUpper(strings.TrimSpace(raw))
	if v == "" {
		return ""
	}
	return "device-serial:" + hexOf(v)
}

// uuidKey is the device-uuid key of a raw UUID, or "" for an empty one.
func uuidKey(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return ""
	}
	return "device-uuid:" + hexOf(v)
}

// nonEmpty drops empty keys.
func nonEmpty(keys []string) []string {
	var out []string
	for _, k := range keys {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

// agentOn is an agent observation seen on device:<name> by a connector.
func agentOn(connector, name string, keys ...string) Input {
	return Input{Observation: schema.Observation{
		SchemaVersion: "2",
		Kind:          schema.KindAgent,
		Collector:     connector,
		Connector:     connector,
		Role:          schema.RoleFound,
		Source:        "device:" + name,
		ObservedAt:    "2026-12-01T09:00:00Z",
		Layer:         2,
		AgentType:     "personal_agent",
		Name:          "assistant",
		Confidence:    80,
		Keys:          nonEmpty(keys),
	}}
}

// deviceObs is a device observation of a machine with an owner address.
func deviceObs(connector, name, owner string, keys ...string) Input {
	attrs := schema.Attributes{}
	if owner != "" {
		attrs["owner"] = owner
	}
	return Input{Observation: schema.Observation{
		SchemaVersion: "2",
		Kind:          schema.KindDevice,
		Collector:     connector,
		Connector:     connector,
		Role:          schema.RoleIdentity,
		Source:        "device:" + name,
		ObservedAt:    "2026-12-01T09:00:00Z",
		Keys:          nonEmpty(keys),
		Attributes:    attrs,
	}}
}

func resolve(t *testing.T, inputs []Input) ([]int, []device, []string) {
	t.Helper()
	of, devs, gaps, err := resolveDevices(inputs, embedded(t), state.New(), testAt)
	if err != nil {
		t.Fatal(err)
	}
	return of, devs, gaps
}

func TestDeviceKeyVectors(t *testing.T) {
	if got, want := serialKey(" C02ABC123XYZ\n"), "device-serial:fbf6bd81298995a363f1418b2941bb4c995696c93f3a27e2cb83d7703b030927"; got != want {
		t.Errorf("serial: %s", got)
	}
	if got, want := uuidKey("4C4C4544-0035-4B10-8044-B2C04F4E4D32"), "device-uuid:da64b0898de3cfd2c7d08e7cdfdd073f8aaf7ad6926587dc0d6c75b35839f10b"; got != want {
		t.Errorf("uuid: %s", got)
	}
	junk := serialKey("Default string")
	if junk != "device-serial:8f39772c5f779a983f65f770689a1b09825742851f82aedfb0e7c643786153cc" {
		t.Fatalf("junk serial: %s", junk)
	}
	zero := uuidKey("00000000-0000-0000-0000-000000000000")
	_, devs, gaps := resolve(t, []Input{agentOn("endpoint", "dev-0142", junk, zero), agentOn("fleet", "dev-0142", junk, zero)})
	if len(devs) != 2 || !devs[0].Weak || !devs[1].Weak || len(gaps) != 0 {
		t.Errorf("junk keys joined or added a gap: %+v %v", devs, gaps)
	}
}
