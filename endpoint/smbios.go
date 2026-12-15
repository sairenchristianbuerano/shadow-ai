package endpoint

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// parseSMBIOS reads the system serial and UUID (structure type 1) from a raw
// SMBIOS firmware table as Windows returns it (an 8-byte header, then the
// structures). Garbage gives empty strings.
func parseSMBIOS(raw []byte) (serial, uuid string) {
	if len(raw) < 8 {
		return "", ""
	}
	n := int(binary.LittleEndian.Uint32(raw[4:8]))
	t := raw[8:]
	if n >= 0 && n < len(t) {
		t = t[:n]
	}
	i := 0
	for i+4 <= len(t) {
		typ, l := t[i], int(t[i+1])
		if l < 4 || i+l > len(t) {
			return "", ""
		}
		end := -1
		for j := i + l; j+1 < len(t); j++ {
			if t[j] == 0 && t[j+1] == 0 {
				end = j
				break
			}
		}
		if end < 0 {
			end = len(t) // unterminated last structure: use what is there
		}
		if typ == 1 {
			form := t[i : i+l]
			var strs [][]byte
			if end > i+l {
				strs = bytes.Split(t[i+l:end], []byte{0})
			}
			if l > 7 {
				if idx := int(form[7]); idx >= 1 && idx <= len(strs) {
					serial = string(bytes.TrimSpace(strs[idx-1]))
				}
			}
			if l >= 24 {
				d := form[8:24]
				uuid = fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
					binary.LittleEndian.Uint32(d[0:4]),
					binary.LittleEndian.Uint16(d[4:6]),
					binary.LittleEndian.Uint16(d[6:8]),
					binary.BigEndian.Uint16(d[8:10]),
					d[10:16])
			}
			return serial, uuid
		}
		if typ == 127 {
			break
		}
		i = end + 2
	}
	return "", ""
}
