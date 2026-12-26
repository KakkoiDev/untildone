package actions

import (
	"os"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// TestTables runs the tables of the contract that every implementation has to pass (tests/cases).
func TestTables(t *testing.T) {
	parsed := func(given any) any {
		action, problem := Parse(given.(string))
		if action == nil {
			return py.NewObject("problem", problem)
		}
		fields := action.fields.Copy()
		if action.Partial {
			fields.Set("partial", true)
		}
		return py.NewObject("action", fields)
	}
	content := func(given any) any {
		in := given.(*py.Object)
		text, partial := Body(in.String("text"), in.Get("cut") == true, in.String("started"))
		return py.NewObject("content", text, "partial", partial)
	}
	for name, rule := range map[string]func(any) any{
		"read_action": parsed, "cut_action": parsed, "file_content": content, "cut_content": content,
		"code_block_opening": func(given any) any { return Opening(given.(string)) },
		"double_escaped": func(given any) any {
			return Unescaped(given.(*py.Object).String("path"), given.(*py.Object).String("text"))
		},
	} {
		text, err := os.ReadFile("../../tests/cases/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		table, err := py.Loads(string(text))
		if err != nil {
			t.Fatal(err)
		}
		cases := table.(*py.Object).Get("cases").([]any)
		for _, one := range cases {
			one := one.(*py.Object)
			if got, want := py.Dumps(rule(one.Get("in")), false), py.Dumps(one.Get("out"), false); got != want {
				t.Errorf("%s, %s: %s\n got %s\nwant %s", name, one.String("name"), py.Dumps(one.Get("in"), false), got, want)
			}
		}
		t.Log(name, len(cases))
	}
}
