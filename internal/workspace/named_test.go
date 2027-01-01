package workspace

import "testing"

func TestATestIsGuardedHoweverTheCheckNamesIt(t *testing.T) {
	s := New(t.TempDir(), nil, 0)
	for _, one := range []struct {
		check, rel string
		is         bool
	}{
		{"cd app && pytest_of_mine test_a.py", "app/test_a.py", true},
		{"cd a && cd b && sh test.sh", "a/b/test.sh", true},
		{"(cd sub; sh ./run_tests.sh)", "sub/run_tests.sh", true},
		{"python3 -m tests.all", "tests/all.py", true},
		{`python3 -c "import test_a"`, "test_a.py", true},
		{"python3 -c 'import checkout'", "checkout.py", false},
		{`sh test\ one.sh`, "test one.sh", true},
		{`sh "` + s.Root + `/test.sh"`, "test.sh", true},
		{`sh "$(pwd)"/test.sh`, "test.sh", true},
		{"sh tests/*.sh", "tests/a.sh", true},
		{"cd tests && for f in test_*.sh; do sh $f; done", "tests/test_a.sh", true},
		{"python3 -m py_compile *.py", "checkout.py", false},
		{`python3 "test app.py"; echo ok`, "test app.py", true},
		{`(python3 'test app.py')`, "test app.py", true},
		{`python3 "test app.py"|grep -q ok`, "test app.py", true},
		{`python3 "test app.py">/dev/null`, "test app.py", true},
		{`[ "$(python3 'test app.py')" = ok ] && echo "it's"`, "test app.py", true},
		{"# it's (the) test\npython3 \"test app.py\"; true", "test app.py", true},
		{"sh tests/a+b.sh; true", "tests/a+b.sh", true},
		{`cd tests/a\ b && sh check.sh`, "tests/a b/check.sh", true},
		{`echo "test app.py is missing"; true`, "test app.py", false},
		{"cd sub && python3 test_a.py", "sub/other_test_b.py", false},
	} {
		if got := s.named([]string{one.check})(one.rel); got != one.is {
			t.Errorf("%q names %q: %v", one.check, one.rel, got)
		}
	}
}
