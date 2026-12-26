package engine

import (
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func lockSeen(file *os.File) sight {
	var info syscall.Stat_t
	if syscall.Fstat(int(file.Fd()), &info) != nil {
		return maybe
	}
	table, err := os.ReadFile("/proc/locks") // 1: FLOCK  ADVISORY  WRITE 1234 fe:00:5678 0 EOF
	if err != nil {
		return maybe
	}
	seen := free
	for line := range strings.Lines(string(table)) {
		words := strings.Fields(line)
		if len(words) != 8 || words[1] != "FLOCK" {
			continue
		}
		place := strings.Split(words[5], ":")
		if len(place) != 3 || place[2] != strconv.FormatUint(info.Ino, 10) {
			continue
		}
		major, _ := strconv.ParseUint(place[0], 16, 32)
		minor, _ := strconv.ParseUint(place[1], 16, 32)
		if major == uint64(unix.Major(uint64(info.Dev))) && minor == uint64(unix.Minor(uint64(info.Dev))) {
			return taken
		}
		seen = maybe // some file systems give another device here
	}
	return seen
}
