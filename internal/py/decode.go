package py

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Decode is data.decode("utf-8", "replace"): one U+FFFD for each part that could not go on, not for each byte.
func Decode(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	var out strings.Builder
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && n == 1 {
			n = broken(data[i:])
		}
		out.WriteRune(r)
		i += n
	}
	return out.String()
}

// broken is how many bytes are the beginning of a character that does not go on.
func broken(b []byte) int {
	low, high, more := byte(0x80), byte(0xbf), 0
	switch c := b[0]; {
	case c >= 0xc2 && c <= 0xdf:
		more = 1
	case c >= 0xe0 && c <= 0xef:
		more = 2
	case c >= 0xf0 && c <= 0xf4:
		more = 3
	}
	switch b[0] {
	case 0xe0:
		low = 0xa0
	case 0xed:
		high = 0x9f
	case 0xf0:
		low = 0x90
	case 0xf4:
		high = 0x8f
	}
	n := 1
	for n <= more && n < len(b) && b[n] >= low && b[n] <= high {
		n, low, high = n+1, 0x80, 0xbf
	}
	return n
}

// Newlines is what reading a file as text does in Python: \r\n and \r become \n.
func Newlines(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// ReadText is Path(name).read_text("utf-8", "replace").
func ReadText(name string) (string, error) {
	if info, err := os.Stat(name); err == nil && !info.Mode().IsRegular() && !info.IsDir() { // opening a pipe waits for ever
		return "", &os.PathError{Op: "read", Path: name, Err: errors.New("not a regular file")}
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	return Newlines(Decode(data)), nil
}

// Round is round(x, places).
func Round(x float64, places int) float64 {
	out, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', places, 64), 64)
	if err != nil {
		return x
	}
	return out
}
