package workspace

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/proc"
)

// Workers that were forked share the data of their parent, and a large file that is only mapped is in no one's way. Both were counted in full for
// each process: a right program was stopped, and told that a loop never ends.
func TestSharedMemoryIsCountedOnce(t *testing.T) {
	s := newSpace(t, "truncate -s 300M big")
	before := proc.Memory
	defer func() { proc.Memory = before }()
	proc.Memory = func() uint64 { return 400 << 20 }
	fork := "import os,time\nx=bytearray(60<<20)\nfor _ in range(6):\n  if os.fork()==0:\n    sum(x[::4096]); time.sleep(0.7); os._exit(0)\nfor _ in range(6): os.wait()\nprint('fine')"
	mapped := "import mmap,time\nf=open('big','r+b')\nm=mmap.mmap(f.fileno(),0)\nsum(m[i] for i in range(0,len(m),4096))\ntime.sleep(0.7)\nprint('fine')"
	for _, program := range []string{"python3 -c \"" + fork + "\"", "python3 -c \"" + mapped + "\""} {
		if code, output := s.Run(program, 30, false); code != 0 || output != "fine" {
			t.Errorf("%s: %d %s", program, code, output)
		}
	}
	if code, output := s.Run("python3 -c \"import time; x=b'1'*(250<<20); time.sleep(20)\"", 30, false); code != RanAway {
		t.Errorf("its own memory: %d %s", code, output)
	}
}
