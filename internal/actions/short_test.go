package actions

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// TestShortGivesEveryFreeTextALargestSize: after it no field of an action can go on without end, and nothing else has changed.
func TestShortGivesEveryFreeTextALargestSize(t *testing.T) {
	plain := py.Dumps(Schema(nil, 240, true, nil, ""), true)
	short := py.Dumps(Short(Schema(nil, 240, true, nil, ""), MaxCommand), true)
	for _, want := range []string{`"command": {"type": "string", "maxLength": 1000}`, `"text": {"type": "string", "maxLength": 500}`} {
		if !strings.Contains(short, want) {
			t.Errorf("%s is missing in\n%s", want, short)
		}
	}
	if strings.Contains(short, `{"type": "string"}`) {
		t.Errorf("a text without a largest size is left:\n%s", short)
	}
	back := strings.NewReplacer(`"type": "string", "maxLength": 1000}`, `"type": "string"}`, `"text": {"type": "string", "maxLength": 500}`, `"text": {"type": "string"}`).Replace(short)
	if back != plain {
		t.Errorf("more than the two sizes has changed:\n%s\n%s", plain, short)
	}
}
