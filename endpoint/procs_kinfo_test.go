package endpoint

import (
	"encoding/binary"
	"testing"
)

func kinfoRecord(pid int32, name string) []byte {
	rec := make([]byte, kinfoSize)
	binary.LittleEndian.PutUint32(rec[kinfoPidOff:], uint32(pid))
	copy(rec[kinfoCommOff:kinfoCommOff+kinfoCommLen], name)
	return rec
}

func TestKinfoProcs(t *testing.T) {
	buf := append(kinfoRecord(1, "launchd"), kinfoRecord(42, "claude")...)
	got := kinfoProcs(buf)
	if len(got) != 2 || got[0].Name != "launchd" || got[1].Name != "claude" {
		t.Fatalf("got %+v", got)
	}
	if got[0].Path != "" {
		t.Fatalf("path should be empty, got %q", got[0].Path)
	}
	if p := kinfoProcs(make([]byte, kinfoSize-1)); len(p) != 0 {
		t.Fatalf("short buffer gave %+v", p)
	}
	if p := kinfoProcs(buf[:len(buf)-1]); len(p) != 0 {
		t.Fatalf("ragged buffer gave %+v", p)
	}
}
