//go:build windows

package winreg

import "testing"

func TestOpenReal(t *testing.T) {
	r := Open()
	vals, err := r.Values(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "CurrentBuild")
	if err != nil || vals["CurrentBuild"] == "" {
		t.Fatalf("CurrentBuild: %v err %v", vals, err)
	}
	subs, err := r.SubKeys(HKLM, "SOFTWARE")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range subs {
		if s == "Microsoft" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Microsoft not in %v", subs)
	}
	if _, err := r.SubKeys(HKLM, `SOFTWARE\No Such Key Here`); err != ErrNotExist {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
}
