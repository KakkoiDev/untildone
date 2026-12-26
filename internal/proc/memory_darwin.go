package proc

import "golang.org/x/sys/unix"

// memory is all there is in this machine, in bytes; 0 when nobody knows.
func memory() uint64 {
	size, _ := unix.SysctlUint64("hw.memsize")
	return size
}
