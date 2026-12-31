package proc

import "os"

// processes are the numbers of all processes, as /proc has them.
func processes() []string {
	folder, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer folder.Close()
	names, _ := folder.Readdirnames(-1)
	out := names[:0]
	for _, name := range names {
		if name[0] >= '0' && name[0] <= '9' {
			out = append(out, name)
		}
	}
	return out
}

// environment of a process, one NUL after each entry: empty when it ended, an error when it is somebody else's.
func environment(pid string) ([]byte, error) { return os.ReadFile("/proc/" + pid + "/environ") }
