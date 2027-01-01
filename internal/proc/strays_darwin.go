package proc

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// processes are the numbers of all processes of this user.
func processes() (out []string) {
	all, _ := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	for _, one := range all {
		out = append(out, strconv.Itoa(int(one.Proc.P_pid)))
	}
	return out
}

// environment of a process, one NUL after each entry, with its arguments in front. The system leaves it out for its own programs (what is in
// /bin and /usr/bin); Python, Node and what a compiler made have it.
func environment(pid string) ([]byte, error) {
	number, err := strconv.Atoi(pid)
	if err != nil {
		return nil, err
	}
	return unix.SysctlRaw("kern.procargs2", number)
}

// Adopt, descends and collect are for Linux: here nobody gets the program whose parent ended.
func Adopt() {}

func descends(string) bool { return false }

func collect(int) {}
