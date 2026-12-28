package worker

import (
	"os/exec"
	"testing"
)

func TestTheExampleOfTestsRunsWithTheRealCompiler(t *testing.T) {
	if _, err := exec.LookPath("blood"); err != nil {
		t.Skip("no blood here")
	}
	if !exampleTestsRun() {
		t.Error("blood does not pass the tests that are shown to the model")
	}
}
