package worker

import "testing"

func TestACheckThatGoesIntoAnotherFolder(t *testing.T) {
	root, task := "/home/ann/work", "count the lines of the logs in /var/log"
	t.Setenv("HOME", "/home/ann")
	for check, want := range map[string]string{
		`cd /tmp/tmpXYZ && python3 -I config.py a b | diff - merged.conf`: "/tmp/tmpXYZ",
		`(cd /app && python3 x.py)`:                                       "/app",
		`cd "/app" && python3 x.py`:                                       "/app",
		`cd ~ && python3 x.py`:                                            "~",
		`cd ../other && python3 x.py`:                                     "../other",
		`true; cd / && python3 x.py`:                                      "/",
		`python3 x.py | grep -q ok`:                                       "",
		`cd sub && python3 ../x.py`:                                       "",
		`cd ~/work/sub && python3 x.py`:                                   "",
		`cd /home/ann/work && python3 x.py`:                               "",
		`cd ../work && python3 x.py`:                                      "",
		`cd /tmp && python3 /home/ann/work/x.py`:                          "",
		`cd /var/log && ls`:                                               "",
		`d=$(mktemp -d); cp x.py "$d"; cd "$d" && python3 x.py`:           "",
		`mkdir -p /tmp/n && cp x.py /tmp/n/ && cd /tmp/n && ./x.py`:       "",
		`cd "$(mktemp -d)" && python3 -c 'print(1)'`:                      "",
		`echo 'cd /app' | grep -q app`:                                    "",
	} {
		if got := goesElsewhere(check, root, task); got != want {
			t.Errorf("%s: %q, not %q", check, got, want)
		}
	}
}

func TestATestThatStartsTheProgram(t *testing.T) {
	files := []string{"calc.py"}
	if !starts("subprocess.run([sys.executable, os.path.join(HERE, 'calc.py')])", files) {
		t.Error("a test that runs the program is not seen to")
	}
	for _, test := range []string{"assert os.path.exists('calc.py')", "subprocess.run(['true'])", "import subprocess\nassert True  # calc.py"} {
		if starts(test, files) {
			t.Error("taken for one that runs the program:", test)
		}
	}
}
