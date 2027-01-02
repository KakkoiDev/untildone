package search

import "testing"

// What a browser never draws is not read (P714 (2)): the words inside a <canvas>, a <video> or an <audio> are only for a browser that cannot
// show the thing, the choices of a <datalist> are no part of the page, a <dialog> is closed until a script opens it, and the <annotation> of a
// formula is its source. A page could put words for a model alone into each of them without any style.
func TestWhatABrowserNeverDrawsIsNotRead(t *testing.T) {
	for page, want := range map[string]string{
		`a<canvas id="c">BAD</canvas> b`:                                                                  "a\nb",
		`a<video controls><source src="x.mp4">BAD <a href="x.mp4">BAD</a></video> b`:                      "a\nb",
		`a<audio src="x.ogg">BAD</audio> b`:                                                               "a\nb",
		`a<input list="l"><datalist id="l"><option>BAD<option value="x">BAD</datalist> b`:                 "a\nb",
		`a<dialog><p>BAD</p><form method="dialog"><button>BAD</button></form></dialog> b`:                 "a\nb",
		`a<dialog open><p>seen</p></dialog> b`:                                                            "a\nseen\nb",
		`a <math><semantics><mi>x</mi><annotation encoding="x-tex">BAD</annotation></semantics></math> b`: "a x\nb",
		`a<canvas>BAD b`: "a\nBAD b", // never closed: it would take the rest of the page with it, as the other hidden ones
	} {
		if got := pageText("<body>" + page + "</body>"); got != want {
			t.Errorf("%s: %q, want %q", page, got, want)
		}
	}
}
