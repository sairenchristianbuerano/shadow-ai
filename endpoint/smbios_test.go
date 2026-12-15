package endpoint

import (
	"encoding/binary"
	"testing"
)

func buildSMBIOS(structs ...[]byte) []byte {
	var body []byte
	for _, s := range structs {
		body = append(body, s...)
	}
	hdr := make([]byte, 8)
	binary.LittleEndian.PutUint32(hdr[4:], uint32(len(body)))
	return append(hdr, body...)
}

func TestParseSMBIOS(t *testing.T) {
	type0 := append([]byte{0, 8, 0, 0, 1, 1, 0, 0}, []byte("Acme BIOS\x00\x00")...)
	form1 := make([]byte, 27)
	form1[0], form1[1] = 1, 27
	form1[7] = 2 // serial is the second string
	copy(form1[8:], []byte{0x33, 0x22, 0x11, 0x00, 0x55, 0x44, 0x77, 0x66, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff})
	type1 := append(form1, []byte("Acme\x00SN-0142\x00\x00")...)
	end := []byte{127, 4, 0, 0, 0, 0}
	raw := buildSMBIOS(type0, type1, end)

	serial, uuid := parseSMBIOS(raw)
	if serial != "SN-0142" || uuid != "00112233-4455-6677-8899-aabbccddeeff" {
		t.Fatalf("got %q %q", serial, uuid)
	}
	for n := 0; n < len(raw)-1; n++ {
		s, u := parseSMBIOS(raw[:n]) // must not panic
		if n < 8+len(type0)+27 && (s != "" || u != "") {
			t.Fatalf("truncated at %d gave %q %q", n, s, u)
		}
	}
	if s, u := parseSMBIOS([]byte("garbage")); s != "" || u != "" {
		t.Fatalf("garbage gave %q %q", s, u)
	}
}

func FuzzParseSMBIOS(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0, 4, 0, 0, 0, 127, 4, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = parseSMBIOS(b) })
}
