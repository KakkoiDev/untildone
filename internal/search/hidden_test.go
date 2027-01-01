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

// </p>, </li> and </td> may be left out, and one tag that is not closed must not show what a later one hides (P714).
func TestWhatIsHiddenInATagThatIsNotClosedIsNotRead(t *testing.T) {
	for page, want := range map[string]string{
		`<p hidden>BAD<p>good</p>`:                                 "good",
		`<p hidden>x<p>y</p><p hidden>BAD</p><p>good</p>`:          "y\ngood",
		`<ul><li style="display:none">BAD <b>BAD</b><li>good</ul>`: "- good",
		`<table><tr><td hidden>BAD<td>good</table>`:                "good",
		`a <input hidden>good <i aria-hidden="true"/>seen`:         "a\ngood seen",
		`<div hidden>seen<div hidden>BAD</div>good`:                "seen\ngood",
	} {
		if got := pageText(page); got != want {
			t.Errorf("%s: %q, want %q", page, got, want)
		}
	}
}
