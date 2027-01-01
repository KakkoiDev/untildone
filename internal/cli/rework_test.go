package cli

import "testing"

func TestOnlyApproves(t *testing.T) {
	for said, want := range map[string]bool{
		"that is fine": true, "OK": true, "looks good, thanks!": true, "No, it’s fine.": true, "it works": true, "lgtm": true,
		"": false, "no": false, "no good": false, "It is no good": false, "this": false, "it is not fine": false, "make it look good": false, "correct it": false,
		"fine, but the total is missing": false, "works for 1 and not for 2": false, "the seconds are missing": false, "これでいい": false,
	} {
		if got := onlyApproves(said); got != want {
			t.Errorf("%q: %v", said, got)
		}
	}
}
