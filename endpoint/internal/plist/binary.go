package plist

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf16"
)

const (
	maxObjects = 1 << 20
	// maxVisits bounds the values decoded in total, so objects shared many
	// times cannot expand into an enormous tree.
	maxVisits = 1 << 20
)

type binParser struct {
	data    []byte // everything before the trailer
	offsets []uint64
	refSize int
	onPath  []bool
	visits  int
}

func parseBinary(data []byte) (any, error) {
	if len(data) < len(binaryMagic)+32 {
		return nil, errors.New("plist: binary data too short")
	}
	tr := data[len(data)-32:]
	body := data[:len(data)-32]
	offSize, refSize := int(tr[6]), int(tr[7])
	numObjects := binary.BigEndian.Uint64(tr[8:16])
	top := binary.BigEndian.Uint64(tr[16:24])
	tableOff := binary.BigEndian.Uint64(tr[24:32])
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 {
		return nil, errors.New("plist: bad trailer sizes")
	}
	if numObjects == 0 || numObjects > maxObjects {
		return nil, errors.New("plist: bad object count")
	}
	if top >= numObjects {
		return nil, errors.New("plist: bad top object")
	}
	if tableOff < uint64(len(binaryMagic)) || tableOff > uint64(len(body)) ||
		numObjects*uint64(offSize) > uint64(len(body))-tableOff {
		return nil, errors.New("plist: offset table out of range")
	}
	p := &binParser{data: body, refSize: refSize, offsets: make([]uint64, numObjects), onPath: make([]bool, numObjects)}
	for i := range p.offsets {
		start := tableOff + uint64(i)*uint64(offSize)
		off := beUint(body[start : start+uint64(offSize)])
		if off < uint64(len(binaryMagic)) || off >= tableOff {
			return nil, errors.New("plist: object offset out of range")
		}
		p.offsets[i] = off
	}
	return p.object(top, 0)
}

func beUint(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}

func (p *binParser) object(idx uint64, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errDepth
	}
	if p.onPath[idx] {
		return nil, errors.New("plist: object refers to itself")
	}
	p.visits++
	if p.visits > maxVisits {
		return nil, errors.New("plist: too many objects")
	}
	p.onPath[idx] = true
	defer func() { p.onPath[idx] = false }()

	pos := p.offsets[idx]
	marker := p.data[pos]
	pos++
	hi, lo := marker>>4, int(marker&0xf)
	switch hi {
	case 0x0:
		switch marker {
		case 0x00:
			return nil, nil
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		}
	case 0x1:
		if lo > 3 {
			return nil, errors.New("plist: integer too large")
		}
		b, err := p.take(pos, 1<<lo)
		if err != nil {
			return nil, err
		}
		return int64(beUint(b)), nil
	case 0x2:
		switch lo {
		case 2:
			b, err := p.take(pos, 4)
			if err != nil {
				return nil, err
			}
			return float64(math.Float32frombits(uint32(beUint(b)))), nil
		case 3:
			b, err := p.take(pos, 8)
			if err != nil {
				return nil, err
			}
			return math.Float64frombits(beUint(b)), nil
		}
	case 0x3:
		if marker == 0x33 {
			b, err := p.take(pos, 8)
			if err != nil {
				return nil, err
			}
			f := math.Float64frombits(beUint(b))
			if math.IsNaN(f) || math.Abs(f) > 1<<40 {
				return nil, errors.New("plist: date out of range")
			}
			sec := math.Floor(f)
			return time.Unix(978307200+int64(sec), int64((f-sec)*1e9)).UTC(), nil
		}
	case 0x4, 0x5, 0x6:
		n, pos, err := p.count(lo, pos)
		if err != nil {
			return nil, err
		}
		width := uint64(1)
		if hi == 0x6 {
			width = 2
		}
		if n > uint64(len(p.data)) {
			return nil, errors.New("plist: length out of range")
		}
		b, err := p.take(pos, n*width)
		if err != nil {
			return nil, err
		}
		switch hi {
		case 0x4:
			return append([]byte(nil), b...), nil
		case 0x5:
			for _, c := range b {
				if c >= 0x80 {
					return nil, errors.New("plist: non-ASCII byte in ASCII string")
				}
			}
			return string(b), nil
		default:
			u := make([]uint16, n)
			for i := range u {
				u[i] = binary.BigEndian.Uint16(b[2*i:])
			}
			return string(utf16.Decode(u)), nil
		}
	case 0xA, 0xD:
		n, pos, err := p.count(lo, pos)
		if err != nil {
			return nil, err
		}
		per := uint64(1)
		if hi == 0xD {
			per = 2
		}
		if n > uint64(len(p.data)) {
			return nil, errors.New("plist: length out of range")
		}
		b, err := p.take(pos, n*per*uint64(p.refSize))
		if err != nil {
			return nil, err
		}
		ref := func(i uint64) (uint64, error) {
			r := beUint(b[i*uint64(p.refSize) : (i+1)*uint64(p.refSize)])
			if r >= uint64(len(p.offsets)) {
				return 0, errors.New("plist: object reference out of range")
			}
			return r, nil
		}
		if hi == 0xA {
			out := make([]any, 0, n)
			for i := uint64(0); i < n; i++ {
				r, err := ref(i)
				if err != nil {
					return nil, err
				}
				v, err := p.object(r, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			return out, nil
		}
		m := make(map[string]any, n)
		for i := uint64(0); i < n; i++ {
			kr, err := ref(i)
			if err != nil {
				return nil, err
			}
			vr, err := ref(n + i)
			if err != nil {
				return nil, err
			}
			kv, err := p.object(kr, depth+1)
			if err != nil {
				return nil, err
			}
			k, ok := kv.(string)
			if !ok {
				return nil, errors.New("plist: dict key is not a string")
			}
			if _, dup := m[k]; dup {
				return nil, errors.New("plist: duplicate dict key")
			}
			v, err := p.object(vr, depth+1)
			if err != nil {
				return nil, err
			}
			m[k] = v
		}
		return m, nil
	}
	return nil, fmt.Errorf("plist: unsupported object marker 0x%02x", marker)
}

// take returns n bytes at pos, or an error when they run past the data.
func (p *binParser) take(pos, n uint64) ([]byte, error) {
	if pos > uint64(len(p.data)) || n > uint64(len(p.data))-pos {
		return nil, errors.New("plist: object runs past the data")
	}
	return p.data[pos : pos+n], nil
}

// count decodes a length held in the marker's low nibble, or in a following
// integer object when the nibble is 0xf.
func (p *binParser) count(lo int, pos uint64) (uint64, uint64, error) {
	if lo != 0xf {
		return uint64(lo), pos, nil
	}
	b, err := p.take(pos, 1)
	if err != nil {
		return 0, 0, err
	}
	if b[0]>>4 != 0x1 || b[0]&0xf > 3 {
		return 0, 0, errors.New("plist: bad length marker")
	}
	size := uint64(1) << (b[0] & 0xf)
	v, err := p.take(pos+1, size)
	if err != nil {
		return 0, 0, err
	}
	n := beUint(v)
	if size == 8 && n > math.MaxInt64 {
		return 0, 0, errors.New("plist: negative length")
	}
	return n, pos + 1 + size, nil
}
