//go:build darwin

package detect

import "golang.org/x/sys/unix"

const maxProcesses = 100000

// listProcesses reads the process table.
func listProcesses() ([]string, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	var names []string
	for i := range procs {
		if len(names) >= maxProcesses {
			break
		}
		if n := unix.ByteSliceToString(procs[i].Proc.P_comm[:]); n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}
