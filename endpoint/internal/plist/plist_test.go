package plist

import (
	"encoding/binary"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>Example</string>
	<key>CFBundleShortVersionString</key>
	<string>1.2.3</string>
</dict>
</plist>
`

func TestParse_XMLInfoPlist(t *testing.T) {
	v, err := Parse([]byte(infoPlist))
	if err != nil {
		t.Fatal(err)
	}
	if got := v.(map[string]any)["CFBundleShortVersionString"]; got != "1.2.3" {
		t.Fatalf("got %v", got)
	}
}

func TestParse_XMLTypes(t *testing.T) {
	in := `<plist version="1.0"><dict>
<key>d</key><dict><key>x</key><string>y</string></dict>
<key>a</key><array><string>p</string><true/><false/></array>
<key>n</key><integer>42</integer>
<key>r</key><real>1.5</real>
<key>when</key><date>2024-01-02T03:04:05Z</date>
<key>blob</key><data>aGVs
bG8=</data>
</dict></plist>`
	v, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"d":    map[string]any{"x": "y"},
		"a":    []any{"p", true, false},
		"n":    int64(42),
		"r":    1.5,
		"when": time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		"blob": []byte("hello"),
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got %#v", v)
	}
}

func TestParse_XMLRefuses(t *testing.T) {
	deep := "<plist>" + strings.Repeat("<array>", 70) + strings.Repeat("</array>", 70) + "</plist>"
	for _, in := range []string{
		"", "not xml", "<foo/>", "<plist><dict><key>a</key></dict></plist>", "<plist><dict><string>a</string></dict></plist>",
		"<plist><integer>x</integer></plist>", "<plist><data>!!</data></plist>", "<plist><weird/></plist>",
		"<plist><dict><key>a</key><true/><key>a</key><true/></dict></plist>", deep, "<plist><array>",
	} {
		if v, err := Parse([]byte(in)); err == nil {
			t.Errorf("%q: want error, got %#v", in, v)
		}
	}
}

// encoder is a minimal bplist00 writer for tests: 1-byte refs, 2-byte offsets.
type encoder struct{ objs [][]byte }

func (e *encoder) lenHead(hi byte, n int) []byte {
	if n < 15 {
		return []byte{hi<<4 | byte(n)}
	}
	return []byte{hi<<4 | 0xf, 0x10, byte(n)}
}

func (e *encoder) add(v any) int {
	idx := len(e.objs)
	e.objs = append(e.objs, nil)
	var b []byte
	switch x := v.(type) {
	case string:
		b = append(e.lenHead(5, len(x)), x...)
	case int:
		b = []byte{0x13, 0, 0, 0, 0, 0, 0, 0, byte(x)}
	case bool:
		b = []byte{0x08}
		if x {
			b = []byte{0x09}
		}
	case []any:
		var refs []byte
		for _, c := range x {
			refs = append(refs, byte(e.add(c)))
		}
		b = append(e.lenHead(0xA, len(x)), refs...)
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var kr, vr []byte
		for _, k := range keys {
			kr = append(kr, byte(e.add(k)))
		}
		for _, k := range keys {
			vr = append(vr, byte(e.add(x[k])))
		}
		b = append(append(e.lenHead(0xD, len(x)), kr...), vr...)
	default:
		panic("unsupported test value")
	}
	e.objs[idx] = b
	return idx
}

func encodeBinary(v any) []byte {
	e := &encoder{}
	e.add(v)
	out := []byte("bplist00")
	offs := make([]int, len(e.objs))
	for i, o := range e.objs {
		offs[i] = len(out)
		out = append(out, o...)
	}
	tableOff := len(out)
	for _, o := range offs {
		out = append(out, byte(o>>8), byte(o))
	}
	return append(out, trailer(2, 1, uint64(len(e.objs)), 0, uint64(tableOff))...)
}

func trailer(offSize, refSize byte, n, top, tableOff uint64) []byte {
	t := make([]byte, 32)
	t[6], t[7] = offSize, refSize
	binary.BigEndian.PutUint64(t[8:], n)
	binary.BigEndian.PutUint64(t[16:], top)
	binary.BigEndian.PutUint64(t[24:], tableOff)
	return t
}

func TestParse_Binary(t *testing.T) {
	in := map[string]any{"Settings": "{}", "n": 7, "on": true, "list": []any{"a"}}
	v, err := Parse(encodeBinary(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"Settings": "{}", "n": int64(7), "on": true, "list": []any{"a"}}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got %#v", v)
	}
	long := strings.Repeat("x", 40)
	v, err = Parse(encodeBinary([]any{long}))
	if err != nil || v.([]any)[0] != long {
		t.Fatalf("long string: %v %v", v, err)
	}
}

func TestParse_BinaryHostile(t *testing.T) {
	good := encodeBinary(map[string]any{"a": "b"})
	hdr := []byte("bplist00")
	// One array at offset 8 whose only element is itself.
	self := append(append([]byte{}, hdr...), 0xA1, 0x00, 0x08)
	self = append(self, trailer(1, 1, 1, 0, 10)...)
	// A chain of arrays that each list the next one twice: 2^40 paths.
	chain := append([]byte{}, hdr...)
	var offs []byte
	const n = 40
	for i := 0; i < n; i++ {
		offs = append(offs, byte(len(chain)))
		chain = append(chain, 0xA2, byte(i+1), byte(i+1))
	}
	offs = append(offs, byte(len(chain)))
	chain = append(chain, 0xA0)
	tableOff := len(chain)
	chain = append(append(chain, offs...), trailer(1, 1, n+1, 0, uint64(tableOff))...)
	// A string longer than the file.
	longStr := append(append([]byte{}, hdr...), 0x5F, 0x13, 0xFF, 0x08)
	longStr = append(longStr, trailer(1, 1, 1, 0, 12)...)

	cases := map[string][]byte{
		"truncated trailer": good[:len(good)-5],
		"magic only":        hdr,
		"offset past end": func() []byte {
			b := append([]byte{}, good...)
			b[len(b)-32-1] = 0xFF
			b[len(b)-32-2] = 0xFF
			return b
		}(),
		"table past end":    append(append([]byte{}, hdr...), trailer(1, 1, 1, 0, 1<<40)...),
		"huge object count": append(append([]byte{}, hdr...), trailer(1, 1, 1<<40, 0, 8)...),
		"zero objects":      append(append([]byte{}, hdr...), trailer(1, 1, 0, 0, 8)...),
		"bad top":           append(append([]byte{}, hdr...), trailer(1, 1, 1, 5, 8)...),
		"bad sizes":         append(append([]byte{}, hdr...), trailer(0, 9, 1, 0, 8)...),
		"self array":        self,
		"shared chain":      chain,
		"string too long":   longStr,
	}
	for name, b := range cases {
		if v, err := Parse(b); err == nil {
			t.Errorf("%s: want error, got %#v", name, v)
		}
	}
}

func TestParse_BinaryDepth(t *testing.T) {
	var v any = "x"
	for i := 0; i < 70; i++ {
		v = []any{v}
	}
	if _, err := Parse(encodeBinary(v)); err == nil {
		t.Fatal("want depth error")
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(infoPlist))
	f.Add([]byte("<plist><array><integer>1</integer></array></plist>"))
	f.Add(encodeBinary(map[string]any{"Settings": "{}", "n": 7, "on": true, "list": []any{"a"}}))
	f.Add([]byte("bplist00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data)
	})
}
