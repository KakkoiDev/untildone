package py

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDecodeAndRoundOfPython(t *testing.T) {
	data, err := os.ReadFile("testdata/decode.json")
	if err != nil {
		t.Fatal(err)
	}
	var all struct{ Decode, Round [][]any }
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	for _, row := range all.Decode {
		b := []byte{}
		for _, n := range row[0].([]any) {
			b = append(b, byte(n.(float64)))
		}
		if got := Decode(b); got != row[1] {
			t.Errorf("% x: %q, not %q", b, got, row[1])
		}
	}
	for _, row := range all.Round {
		if got := Round(row[0].(float64), int(row[1].(float64))); got != row[2] {
			t.Errorf("%v: %v", row, got)
		}
	}
	t.Log(len(all.Decode), len(all.Round))
	if got := Newlines("a\r\nb\rc\n\r\n\r"); got != "a\nb\nc\n\n\n" {
		t.Errorf("%q", got)
	}
}
