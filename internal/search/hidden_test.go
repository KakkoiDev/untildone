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

// What the page of a README does not show (P714).
func TestWhatAReadmeHidesIsNotRead(t *testing.T) {
	for text, want := range map[string]string{
		"a\n<!-- old:\n```\nBAD\n```\n-->\nb":              "a\n\nb",
		"a\n<!--\n```\nBAD\n``` --> seen\nb":               "a\n seen\nb",
		"a\n\n<!-- BAD\n```\nBAD\n```\nBAD":                "a",
		"a\n\n[//]: # (BAD)\n[comment]: <> (BAD)\nb":       "a\n\nb",
		"```\n<!-- kept\n```\nb\n```\n-->\n```":            "```\n<!-- kept\n```\nb\n```\n-->\n```",
		"`<!--` b\n```\nkept\n```\n`-->` c":                "`<!--` b\n```\nkept\n```\n`-->` c",
		"[1]: https://a.example\na <!-- x\ny --> b <!-- c": "[1]: https://a.example\na  b <!-- c",
	} {
		if got := markdown(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
