package workspace

import "testing"

func TestAPipeBehindANotIsJudgedByItsLastCommand(t *testing.T) {
	s := newSpace(t, "true")
	const crash = `python3 -c 'print("ok; it is | so", flush=True); 1/0' 2>&1`
	for _, check := range []string{"! " + crash + " | grep -q Traceback", "true && ! " + crash + " | grep -q ok", "! " + crash + " | grep -q ok && true", "false; ! " + crash + " | grep -q ok;",
		"! { " + crash + "; } | grep -q ok\n", "echo a || true\n! " + crash + " | grep -q 'not there' && false"} {
		if code, _ := s.Prove(check, 20, false); code == 0 {
			t.Errorf("passed: %s", check)
		}
		if code, _, _ := s.Traced(check, 20); code == 0 {
			t.Errorf("passed when traced: %s", check)
		}
	}
	// what is not there stays so, and nothing becomes looser
	for _, check := range []string{"! " + crash + " | grep -q nowhere", "! echo a | grep -q b", "! grep -q x /dev/null", "! { false | true; } && true"} {
		if code, _ := s.Prove(check, 20, false); code != 0 {
			t.Errorf("did not pass: %s", check)
		}
	}
	if code, _ := s.Prove(crash+" | grep -q ok", 20, false); code == 0 {
		t.Error("a program that fails passes without a `!`")
	}
	// Here a `!` that fails would let more pass: they stay as they are.
	for _, check := range []string{"if ! " + crash + " | grep -q ok; then exit 1; fi", "! a | grep b || exit 1", "! a | grep b && exit 1; true", "! a || ! b | c", "echo '! a | b'",
		"! a | b # it's", "! cat <<E | grep x\na\nE", "! a 'b", "for f in a b; do ! a | b; done", "! true 2>&1", "( ! a | b )"} {
		if got := notInPipe(check); got != check {
			t.Errorf("%s: %s", check, got)
		}
	}
}
