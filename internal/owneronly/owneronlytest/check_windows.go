package owneronlytest

import (
	"reflect"
	"syscall"
	"testing"
	"unsafe"
)

var (
	advapi32             = syscall.NewLazyDLL("advapi32.dll")
	procGetFileSecurityW = advapi32.NewProc("GetFileSecurityW")
)

const (
	daclSecurityInformation = 0x4
	fileAllAccess           = 0x1f01ff

	// inheritBoth lets files and folders made later inherit the entry.
	inheritBoth = 0x3
)

type ace struct {
	typ, flags uint8
	mask       uint32
	sid        string
}

// Folder fails t unless path has a protected access list with one entry:
// full access for the user the tests run as, inherited by what is made in
// the folder.
func Folder(t testing.TB, path string) {
	t.Helper()
	check(t, path, inheritBoth)
}

// File fails t unless path has a protected access list with one entry: full
// access for the user the tests run as.
func File(t testing.TB, path string) {
	t.Helper()
	check(t, path, 0)
}

func check(t testing.TB, path string, flags uint8) {
	t.Helper()
	protected, aces := readDACL(t, path)
	if !protected {
		t.Errorf("%s: the access list inherits entries", path)
	}
	want := []ace{{typ: 0, flags: flags, mask: fileAllAccess, sid: userSID(t)}}
	if !reflect.DeepEqual(aces, want) {
		t.Errorf("%s: access list %+v, want %+v", path, aces, want)
	}
}

// readDACL returns whether the access list of path is protected from
// inheritance, and its entries.
func readDACL(t testing.TB, path string) (bool, []ace) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	var need uint32
	// The first call only reports the size, so it fails on purpose.
	procGetFileSecurityW.Call(uintptr(unsafe.Pointer(name)), daclSecurityInformation, 0, 0, uintptr(unsafe.Pointer(&need)))
	if need == 0 {
		t.Fatalf("GetFileSecurityW gave no size for %s", path)
	}
	buf := make([]uint32, (need+3)/4)
	r, _, err := procGetFileSecurityW.Call(uintptr(unsafe.Pointer(name)), daclSecurityInformation,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(need), uintptr(unsafe.Pointer(&need)))
	if r == 0 {
		t.Fatalf("GetFileSecurityW %s: %v", path, err)
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*4)
	u16 := func(i int) int { return int(b[i]) | int(b[i+1])<<8 }
	u32 := func(i int) uint32 { return uint32(u16(i)) | uint32(u16(i+2))<<16 }
	protected := u16(2)&0x1000 != 0
	off := int(u32(16))
	if off == 0 {
		return protected, nil
	}
	count := u16(off + 4)
	var aces []ace
	at := off + 8
	for i := 0; i < count; i++ {
		sid, err := (*syscall.SID)(unsafe.Pointer(&b[at+8])).String()
		if err != nil {
			t.Fatal(err)
		}
		aces = append(aces, ace{typ: b[at], flags: b[at+1], mask: u32(at + 4), sid: sid})
		at += u16(at + 2)
	}
	return protected, aces
}

// userSID returns the SID of the user the tests run as.
func userSID(t testing.TB) string {
	t.Helper()
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		t.Fatal(err)
	}
	return sid
}
