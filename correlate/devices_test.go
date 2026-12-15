package correlate

import (
	"math/rand"
	"slices"
	"testing"

	"github.com/trustabl/shadow-ai/schema"
)

func TestJunkSerialDropped(t *testing.T) {
	k := serialKey("To be filled by O.E.M.")
	of, devs, gaps := resolve(t, []Input{agentOn("endpoint", "dev-0142", k), agentOn("endpoint", "dev-0143", k)})
	if len(devs) != 2 || !devs[0].Weak || !devs[1].Weak || of[0] == of[1] || len(gaps) != 0 {
		t.Errorf("devices %+v gaps %v", devs, gaps)
	}
}

func TestJunkUUIDAndMDMDropped(t *testing.T) {
	u := uuidKey("FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF")
	m := ""
	for _, v := range []string{"unknown", "none", "default", "0", "n/a", "null"} {
		if embedded(t).IsJunkDeviceValue(v) {
			m = "device-mdm:jamf:" + v
			break
		}
	}
	if _, ok := schema.ParseKey(m); !ok {
		t.Fatalf("no junk id makes a valid mdm key: %q", m)
	}
	_, devs, gaps := resolve(t, []Input{agentOn("endpoint", "dev-0142", u, m), agentOn("fleet", "dev-0143", u, m)})
	if len(devs) != 2 || len(gaps) != 0 {
		t.Errorf("devices %+v gaps %v", devs, gaps)
	}
}

func TestUUIDConflictRefused(t *testing.T) {
	u := uuidKey("4C4C4544-0035-4B10-8044-B2C04F4E4D32")
	of, devs, gaps := resolve(t, []Input{
		agentOn("endpoint", "dev-0142", serialKey("S1"), u),
		agentOn("fleet", "dev-0143", serialKey("S2"), u),
	})
	if len(devs) != 2 || of[0] == of[1] || !slices.Equal(gaps, []string{"key_conflict.device-uuid"}) {
		t.Errorf("devices %+v gaps %v", devs, gaps)
	}
}

func TestMDMCapRefused(t *testing.T) {
	var in []Input
	for i := 0; i < 21; i++ {
		in = append(in, agentOn("fleet", "dev-"+string(rune('a'+i)), "device-mdm:jamf:42"))
	}
	_, devs, gaps := resolve(t, in)
	if len(devs) != 21 || !slices.Equal(gaps, []string{"key_conflict.device-mdm"}) {
		t.Errorf("%d devices, gaps %v", len(devs), gaps)
	}
	for _, d := range devs {
		if !d.Weak {
			t.Errorf("a refused key must not name a strong device")
		}
	}
}

func TestSerialJoinsSources(t *testing.T) {
	s := serialKey("C02ABC123XYZ")
	of, devs, gaps := resolve(t, []Input{agentOn("endpoint", "dev-0142", s), agentOn("fleet", "dev-0142", s, uuidKey("4C4C4544-0035-4B10-8044-B2C04F4E4D32"))})
	if len(devs) != 1 || of[0] != 0 || of[1] != 0 || devs[0].Weak || len(gaps) != 0 {
		t.Fatalf("devices %+v gaps %v", devs, gaps)
	}
	if devs[0].ID == "" || devs[0].Names[0] != "dev-0142" {
		t.Errorf("device %+v", devs[0])
	}
}

func TestWeakDevicePerSource(t *testing.T) {
	of, devs, _ := resolve(t, []Input{agentOn("endpoint", "dev-0142"), agentOn("fleet", "dev-0142")})
	if len(devs) != 2 || of[0] == of[1] || !devs[0].Weak || len(devs[0].Aliases) != 0 {
		t.Errorf("devices %+v", devs)
	}
}

func TestNotMachineSide(t *testing.T) {
	in := agentOn("cloud", "x")
	in.Observation.Source = "idp:okta"
	of, devs, _ := resolve(t, []Input{in})
	if of[0] != -1 || len(devs) != 0 {
		t.Errorf("%v %+v", of, devs)
	}
}

func TestDeviceOwner(t *testing.T) {
	s := serialKey("C02ABC123XYZ")
	_, devs, _ := resolve(t, []Input{
		deviceObs("fleet", "dev-0142", "lee@corp.test", s),
		deviceObs("endpoint", "dev-0142", "dana@corp.test", s),
		deviceObs("jamf", "dev-0142", "not an address", s),
	})
	if len(devs) != 1 || devs[0].Owner != "dana@corp.test" {
		t.Errorf("%+v", devs)
	}
}

func TestJoinOrderIndependent(t *testing.T) {
	u := uuidKey("4C4C4544-0035-4B10-8044-B2C04F4E4D32")
	in := []Input{
		agentOn("endpoint", "dev-0142", serialKey("S1"), u),
		agentOn("fleet", "dev-0143", serialKey("S2"), u),
		agentOn("fleet", "dev-0144", serialKey("S1")),
		agentOn("jamf", "dev-0145", "device-mdm:jamf:7"),
		agentOn("jamf", "dev-0146"),
	}
	run := func(order []int) (map[string]string, []string) {
		shuffled := make([]Input, len(in))
		for i, o := range order {
			shuffled[i] = in[o]
		}
		of, devs, gaps := resolve(t, shuffled)
		byName := map[string]string{}
		for i, o := range order {
			byName[in[o].Observation.Source+"/"+in[o].Observation.Connector] = devs[of[i]].ID
		}
		return byName, gaps
	}
	base, baseGaps := run([]int{0, 1, 2, 3, 4})
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 20; n++ {
		got, gaps := run(rng.Perm(len(in)))
		if len(got) != len(base) || !slices.Equal(gaps, baseGaps) {
			t.Fatalf("gaps %v vs %v", gaps, baseGaps)
		}
		for k, v := range base {
			if got[k] != v {
				t.Fatalf("%s: %s vs %s", k, got[k], v)
			}
		}
	}
}

func TestKeylessRowJoinsItsSourcesDevice(t *testing.T) {
	s := serialKey("C02ABC123XYZ")
	of, devs, _ := resolve(t, []Input{agentOn("endpoint", "dev-0142", s), agentOn("endpoint", "dev-0142")})
	if len(devs) != 1 || of[0] != of[1] || devs[0].Weak {
		t.Fatalf("a keyless row must join its source's device: %v %+v", of, devs)
	}
	// Two strong devices of one source and name: no way to choose, so weak.
	_, devs, _ = resolve(t, []Input{
		agentOn("endpoint", "dev-0142", s),
		agentOn("endpoint", "dev-0142", serialKey("C02DEF456UVW")),
		agentOn("endpoint", "dev-0142"),
	})
	if len(devs) != 3 {
		t.Errorf("an ambiguous keyless row must stay weak: %+v", devs)
	}
	// One install seen twice by one source, once without a key: one record.
	res := run(t, []Input{
		installOn("endpoint", "dev-0142", "claude-code", s),
		installOn("endpoint", "dev-0142", "claude-code"),
	})
	if len(res.Agents) != 1 {
		t.Errorf("want one record: %+v", res.Agents)
	}
}
