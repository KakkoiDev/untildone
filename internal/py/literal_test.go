package py

import (
	"regexp"
	"testing"
)

func TestALiteralFindsAnyText(t *testing.T) {
	for _, name := range []string{"caf\xe9.txt", "a\xff\xfeb", "a+b(1).txt", "日本.txt", ""} {
		if found := regexp.MustCompile(`^` + Literal(name) + `$`); !found.MatchString(name) || found.MatchString(name+"x") {
			t.Errorf("%q: %v", name, found)
		}
	}
}
