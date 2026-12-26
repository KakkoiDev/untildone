package meant

import "testing"

func TestNearest(t *testing.T) {
	names := []string{"run", "draft", "check", "queue", "log", "status"}
	for word, want := range map[string]string{"statsu": "status", "chek": "check", "RUN": "run", "rnu": "run", "logs": "log", "stat": "status", "x": "", "TASK.md": "", "quit": "", "": ""} {
		if got := For(word, names); got != want {
			t.Errorf("%q: %q, want %q", word, got, want)
		}
	}
}
