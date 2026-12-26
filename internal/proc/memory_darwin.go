package proc

import "golang.org/x/sys/unix"

func memory() uint64 {
	size, _ := unix.SysctlUint64("hw.memsize")
	return size
}
