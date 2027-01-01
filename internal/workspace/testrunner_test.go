package workspace

import "testing"

// P346: the tests are protected also when the tool that runs them is given options before the word test.
func TestATestRunWithOptionsIsATestRun(t *testing.T) {
	for _, check := range []string{"mvn test", "mvn -q test", "mvn -B -q test", "mvn clean test", "gradle clean test", "./gradlew --no-daemon test", "./gradlew -q test", "dotnet test", "deno test"} {
		if testRunner.Search(check) == nil {
			t.Errorf("%q is not seen to run tests", check)
		}
	}
	for _, check := range []string{"mvn -q package", "gradle build", "dotnet run -- test"} {
		if testRunner.Search(check) != nil {
			t.Errorf("%q is taken for a test run", check)
		}
	}
}
