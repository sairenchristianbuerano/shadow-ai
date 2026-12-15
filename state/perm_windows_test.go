package state

import (
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

type ace struct {
	typ, flags uint8
	mask       uint32
	sid        string
}

var procGetFileSecurityW = advapi32.NewProc("GetFileSecurityW")

// readDACL returns whether the access list of path is protected from
// inheritance, and its entries.
func readDACL(t *testing.T, path string) (bool, []ace) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	requireNoError(t, err)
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
		requireNoError(t, err)
		aces = append(aces, ace{typ: b[at], flags: b[at+1], mask: u32(at + 4), sid: sid})
		at += u16(at + 2)
	}
	return protected, aces
}

func userSID(t *testing.T) string {
	t.Helper()
	token, err := syscall.OpenCurrentProcessToken()
	requireNoError(t, err)
	defer token.Close()
	user, err := token.GetTokenUser()
	requireNoError(t, err)
	sid, err := user.User.Sid.String()
	requireNoError(t, err)
	return sid
}

func checkOwnerOnly(t *testing.T, path string, flags uint8) {
	t.Helper()
	protected, aces := readDACL(t, path)
	if !protected {
		t.Errorf("%s: the access list inherits entries", path)
	}
	assertEqual(t, []ace{{typ: 0, flags: flags, mask: fileAllAccess, sid: userSID(t)}}, aces, path)
}

func TestPerm_NewFolderIsOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	s, err := Open(dir)
	requireNoError(t, err)
	defer s.Close()
	requireNoError(t, s.Save())
	checkOwnerOnly(t, dir, inheritBoth)
	checkOwnerOnly(t, filepath.Join(dir, stateName), 0)
	checkOwnerOnly(t, filepath.Join(dir, lockName), 0)
}

func TestPerm_FilesInExistingFolderAreOwnerOnly(t *testing.T) {
	dir := t.TempDir() // keeps its inherited access list
	s, err := Open(dir)
	requireNoError(t, err)
	defer s.Close()
	requireNoError(t, s.Save())
	checkOwnerOnly(t, filepath.Join(dir, stateName), 0)
	checkOwnerOnly(t, filepath.Join(dir, lockName), 0)
}
