package safefs

import "syscall"

// sfDataless is SF_DATALESS: the file's data lives in the cloud and reading
// it would download it.
const sfDataless = 0x40000000

func dataless(st *syscall.Stat_t) bool { return st.Flags&sfDataless != 0 }
