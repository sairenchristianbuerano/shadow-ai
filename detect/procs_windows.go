//go:build windows

package detect

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const maxProcesses = 100000

// listProcesses reads the process snapshot.
func listProcesses() ([]string, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := windows.Process32First(snap, &e); err != nil {
		return nil, err
	}
	var names []string
	for len(names) < maxProcesses {
		if n := windows.UTF16ToString(e.ExeFile[:]); n != "" {
			names = append(names, n)
		}
		if err := windows.Process32Next(snap, &e); err != nil {
			break
		}
	}
	return names, nil
}
