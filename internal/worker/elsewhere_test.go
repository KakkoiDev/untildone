package worker

import "testing"

func TestASearchStaysInTheProject(t *testing.T) {
	for command, want := range map[string]string{
		"find / -name '*.x' -not -path '/proc/*' 2>/dev/null | head -50": "/",
		"ls -la; find / -name '*.x'":                                     "/",
		"cat a.txt && find ~ -name a":                                    "~",
		`find "$HOME" -name a`:                                           "$HOME",
		"find -L /home -name a":                                          "/home",
		"find .. -name a":                                                "..",
		"grep -rn fn /home/me":                                           "/home/me",
		"ls -R /":                                                        "/",
		"echo $(find / -name a)":                                         "/",
		`grep -rn "Process.run(" / --include=*.x | head -20`:             "/",
		"grep -rn 'a; b' / ":                                             "/",
		`echo "$(find / -name a)"`:                                       "/",
		`grep -rn "find / -name" src`:                                    "",
		"ls -lr /":                                                       "",
		"ls /":                                                           "",
		"find . -name a":                                                 "",
		"find -name a":                                                   "",
		"find src -name '*.x'":                                           "",
		"find /usr/lib/x -name a":                                        "",
		"find / -maxdepth 1":                                             "",
		"grep -n fn /home/me/work/a.x":                                   "",
		"grep -rn fn /home/me/work":                                      "",
		"find /data -name a":                                             "",
		"echo find / -name a":                                            "",
	} {
		if got := searchesAbove(command, "/home/me/work", "Write a program"); got != want {
			t.Errorf("%s: %q, want %q", command, got, want)
		}
	}
	if got := searchesAbove("find /home/me -name '*.log'", "/home/me/work", "List the log files in /home/me"); got != "" {
		t.Errorf("a folder that the task names may be searched: %q", got)
	}
}
