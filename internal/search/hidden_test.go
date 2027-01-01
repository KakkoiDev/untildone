package search

import "testing"

// A page can hide words for a model with !important as well (P714).
func TestWhatIsHiddenWithImportantIsNotRead(t *testing.T) {
	for _, style := range []string{"opacity:0 !important", "font-size: 0px!important;", "opacity:0! important; color: red"} {
		if got := pageText(`<body>a<div style="` + style + `">for the model</div>b</body>`); got != "a\nb" {
			t.Errorf("%q: %q", style, got)
		}
	}
	if got := pageText(`<body>a <span style="opacity:0.9 !important">seen</span></body>`); got != "a seen" {
		t.Errorf("%q", got)
	}
}
