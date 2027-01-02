package worker

import (
	"fmt"
	"testing"
)

// P1230: a program that reads the file of the example by its name, whatever it is given, followed every variation of what is in that file.
func TestANameTypedIntoTheProgramIsSeen(t *testing.T) {
	sum := "import sys\nprint(sum(map(int, %s.read().split())))\n"
	walk := "import os, sys\nfor name in sorted(os.listdir(%s)):\n    print(os.path.join(%[1]s, name), len(open(os.path.join(%[1]s, name)).read()))\n"
	for _, one := range []struct {
		what, goal, program, command, want string
	}{
		{"the name in its arguments", "`python3 p.py FILE` prints the sum.", fmt.Sprintf(sum, "open(sys.argv[1])"), "python3 p.py nums.txt", ""},
		{"the name typed in", "`python3 p.py FILE` prints the sum.", fmt.Sprintf(sum, "open('nums.txt')"), "python3 p.py nums.txt", "nums.txt"},
		{"the standard input", "It reads numbers from the standard input.", fmt.Sprintf(sum, "sys.stdin"), "python3 p.py < nums.txt", ""},
		{"the name typed in and not the standard input", "It reads numbers from the standard input.", fmt.Sprintf(sum, "open('nums.txt')"), "python3 p.py < nums.txt", "nums.txt"},
		{"a pipe", "It reads numbers from the standard input.", fmt.Sprintf(sum, "open('nums.txt')"), "cat nums.txt | python3 p.py", "nums.txt"},
		{"the task says the name", "`python3 p.py nums.txt` prints the sum of the numbers in nums.txt.", fmt.Sprintf(sum, "open('nums.txt')"), "python3 p.py nums.txt", ""},
		{"a folder, and its paths are printed", "`python3 p.py FOLDER` lists it.", fmt.Sprintf(walk, "sys.argv[1]"), "python3 p.py box", ""},
		{"the name of the folder typed in", "`python3 p.py FOLDER` lists it.", fmt.Sprintf(walk, "'box'"), "python3 p.py box", "box"},
		{"a script", "try.out is what is printed for `bash try.sh`.", fmt.Sprintf(sum, "open(sys.argv[1])"), "bash try.sh", ""},
		{"a script, and the name typed in", "try.out is what is printed for `bash try.sh`.", fmt.Sprintf(sum, "open('nums.txt')"), "bash try.sh", "nums.txt"},
		{"a script that names a file which it does not give to the program", "`python3 p.py` prints the sum of what the script put into data.txt.",
			fmt.Sprintf(sum, "open('data.txt')"), "bash copy.sh", ""},
		{"the same whatever goes in", "`python3 p.py FILE` prints the sum.", "print(12)\n", "python3 p.py nums.txt", ""}, // P191 says that
	} {
		w, _ := idle(t, nil, nil)
		w.state.Goal = one.goal
		putFiles(t, w, map[string]string{"p.py": one.program, "nums.txt": "3\n4\n5\n", "box/a.txt": "a\n", "box/b.txt": "bb\n", "try.sh": "python3 p.py nums.txt\n",
			"copy.sh": "cp nums.txt data.txt\npython3 p.py\n"})
		must(w.space.SaveOriginal(w.store.Dir + "/original"))
		if name, _ := w.readsByName(compared{command: one.command, answer: "want.out"}, one.command); name != one.want {
			t.Errorf("%s: %q, want %q", one.what, name, one.want)
		}
		for _, name := range []string{"nums.txt", "box/a.txt", "try.sh"} {
			if !w.exists(name) || w.exists("nums-other.txt") || w.exists("box-other") {
				t.Errorf("%s: the look changed the project", one.what)
			}
		}
	}
}
