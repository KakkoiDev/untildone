package worker

import (
	"testing"
)

func TestTheExampleOfTestsRunsWithTheRealCompiler(t *testing.T) {
	realBlood(t)
	if !exampleTestsRun() {
		t.Error("blood does not pass the tests that are shown to the model")
	}
}
