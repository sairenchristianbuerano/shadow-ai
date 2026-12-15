package endpoint

import "encoding/binary"

// Layout of one kinfo_proc record from the macOS kern.proc.all sysctl.
const (
	kinfoSize    = 648
	kinfoPidOff  = 40  // int32
	kinfoCommOff = 243 // p_comm, 17 bytes
	kinfoCommLen = 17
)

// kinfoProcs decodes a kern.proc.all buffer into process rows with names
// only. A buffer that is not a whole number of records gives none.
func kinfoProcs(buf []byte) []Process {
	if len(buf) == 0 || len(buf)%kinfoSize != 0 {
		return nil
	}
	var out []Process
	for off := 0; off+kinfoSize <= len(buf); off += kinfoSize {
		rec := buf[off : off+kinfoSize]
		_ = int32(binary.LittleEndian.Uint32(rec[kinfoPidOff:])) // pid, kept for layout checks
		comm := rec[kinfoCommOff : kinfoCommOff+kinfoCommLen]
		n := 0
		for n < len(comm) && comm[n] != 0 {
			n++
		}
		if n == 0 {
			continue
		}
		out = append(out, Process{Name: string(comm[:n])})
	}
	return out
}
