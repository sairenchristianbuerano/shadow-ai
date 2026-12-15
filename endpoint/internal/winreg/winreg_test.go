package winreg

import (
	"errors"
	"reflect"
	"testing"
)

func TestDecodeString(t *testing.T) {
	if got := DecodeString([]byte("a\x00b\x00\x00\x00c\x00")); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := DecodeString([]byte("a\x00b")); got != "a" {
		t.Fatalf("odd length: got %q", got)
	}
	if got := DecodeString(nil); got != "" {
		t.Fatalf("nil: got %q", got)
	}
}

func FuzzDecodeString(f *testing.F) {
	f.Add([]byte("a\x00b\x00"))
	f.Fuzz(func(t *testing.T, b []byte) { _ = DecodeString(b) })
}

const uninstall = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

func TestFake(t *testing.T) {
	data := []byte(`{
	  "HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Zeta": {"DisplayName": "Zeta Tool"},
	  "HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Acme": {"DisplayName": "Acme Agent", "Other": "x"}
	}`)
	f, err := LoadFake(data)
	if err != nil {
		t.Fatal(err)
	}
	subs, err := f.SubKeys(HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`)
	if err != nil || !reflect.DeepEqual(subs, []string{"Acme", "Zeta"}) {
		t.Fatalf("subs %v err %v", subs, err)
	}
	vals, err := f.Values(HKLM, uninstall[5:]+`\Acme`, "DisplayName", "Missing")
	if err != nil || !reflect.DeepEqual(vals, map[string]string{"DisplayName": "Acme Agent"}) {
		t.Fatalf("vals %v err %v", vals, err)
	}
	vals, err = f.Values("hklm", `software\microsoft\windows\currentversion\uninstall\zeta`, "displayname")
	if err != nil || vals["displayname"] != "Zeta Tool" {
		t.Fatalf("lower-case: %v err %v", vals, err)
	}
	if _, err := f.SubKeys(HKLM, `SOFTWARE\Nope`); !errors.Is(err, ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
	if _, err := f.Values(HKU, `S-1-5-21`, "x"); !errors.Is(err, ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
	if _, err := LoadFake([]byte("nope")); err == nil {
		t.Fatal("want a JSON error")
	}
}
