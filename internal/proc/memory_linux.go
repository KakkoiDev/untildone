package proc

import "syscall"

// memory is all there is in this machine, in bytes; 0 when nobody knows.
func memory() uint64 {
	var info syscall.Sysinfo_t
	if syscall.Sysinfo(&info) != nil {
		return 0
	}
	return uint64(info.Totalram) * uint64(info.Unit)
}
