package py

import (
	"errors"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Object is a JSON object that keeps the order of its keys, as a Python dict does.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject makes an object from key, value, key, value, ...
func NewObject(pairs ...any) *Object {
	o := &Object{values: map[string]any{}}
	for i := 0; i+1 < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

// Get is nil when the key is not there.
func (o *Object) Get(key string) any {
	if o == nil {
		return nil
	}
	return o.values[key]
}

// String is "" when the key is not there or holds something else.
func (o *Object) String(key string) string {
	text, _ := o.Get(key).(string)
	return text
}

func (o *Object) Has(key string) bool {
	if o == nil {
		return false
	}
	_, there := o.values[key]
	return there
}

// Set keeps the place of a key that is already there.
func (o *Object) Set(key string, value any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	if _, there := o.values[key]; !there {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

func (o *Object) Delete(key string) {
	if !o.Has(key) {
		return
	}
	delete(o.values, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			return
		}
	}
}

// Keys is a copy, in order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Copy is shallow.
func (o *Object) Copy() *Object {
	out := NewObject()
	for _, key := range o.Keys() {
		out.Set(key, o.values[key])
	}
	return out
}

// ---- reading --------------------------------------------------------------------------------------------------------

const (
	deepest = 5000 // levels; Python gives up at some depth too
	digits  = 4300 // of one integer, the limit of Python's int()
)

var errJSON = errors.New("not valid JSON")

type reader struct {
	text   string
	at     int
	halves bool
}

// Loads reads one value and nothing after it, like json.loads(text, strict=False): *Object, []any, string, int64 or
// *big.Int, float64, bool, nil. A half of a surrogate pair becomes U+FFFD.
func Loads(text string) (any, error) { return (&reader{text: text}).all() }

// LoadsHalves is Loads for a text that comes in pieces: half a surrogate pair stays, as three bytes that JoinHalves knows.
func LoadsHalves(text string) (any, error) { return (&reader{text: text, halves: true}).all() }

// JoinHalves puts pairs together. rest is a first half at the very end, whose other half may still come. What has no other half
// becomes U+FFFD.
func JoinHalves(text string) (whole, rest string) {
	if !strings.Contains(text, "\xED") {
		return text, ""
	}
	half := func(at int) rune { // 0: there is none
		if at+3 > len(text) || text[at] != 0xED || text[at+1] < 0xA0 {
			return 0
		}
		return 0xD000 | rune(text[at+1]&0x3F)<<6 | rune(text[at+2]&0x3F)
	}
	var out strings.Builder
	for at := 0; at < len(text); {
		first := half(at)
		if first == 0 {
			_, size := utf8.DecodeRuneInString(text[at:])
			out.WriteString(text[at : at+size])
			at += size
			continue
		}
		second := half(at + 3)
		switch {
		case first < 0xDC00 && second >= 0xDC00:
			out.WriteRune((first-0xD800)<<10 + second - 0xDC00 + 0x10000)
			at += 3
		case first < 0xDC00 && at+3 == len(text):
			return out.String(), text[at:]
		default:
			out.WriteRune(utf8.RuneError)
		}
		at += 3
	}
	return out.String(), ""
}

func (r *reader) all() (any, error) {
	r.space()
	value, err := r.value(0)
	if err != nil {
		return nil, err
	}
	r.space()
	if r.at != len(r.text) {
		return nil, errJSON
	}
	return value, nil
}

// RawDecode reads the value at the very start of text and says how many bytes it took.
func RawDecode(text string) (any, int, error) {
	r := &reader{text: text}
	value, err := r.value(0)
	return value, r.at, err
}

func (r *reader) space() {
	for r.at < len(r.text) && strings.IndexByte(" \t\n\r", r.text[r.at]) >= 0 {
		r.at++
	}
}

func (r *reader) peek() byte {
	if r.at < len(r.text) {
		return r.text[r.at]
	}
	return 0
}

func (r *reader) value(depth int) (any, error) {
	if depth > deepest {
		return nil, errJSON
	}
	switch c := r.peek(); {
	case c == '"':
		r.at++
		return r.string()
	case c == '{':
		return r.object(depth)
	case c == '[':
		return r.list(depth)
	case c == '-' || c >= '0' && c <= '9':
		if strings.HasPrefix(r.text[r.at:], "-Infinity") {
			r.at += len("-Infinity")
			return math.Inf(-1), nil
		}
		return r.number()
	}
	for _, word := range []struct {
		text  string
		value any
	}{{"null", nil}, {"true", true}, {"false", false}, {"NaN", math.NaN()}, {"Infinity", math.Inf(1)}} {
		if strings.HasPrefix(r.text[r.at:], word.text) {
			r.at += len(word.text)
			return word.value, nil
		}
	}
	return nil, errJSON
}

func (r *reader) object(depth int) (any, error) {
	out := NewObject()
	r.at++
	r.space()
	if r.peek() == '}' {
		r.at++
		return out, nil
	}
	for {
		if r.peek() != '"' {
			return nil, errJSON
		}
		r.at++
		key, err := r.string()
		if err != nil {
			return nil, err
		}
		r.space()
		if r.peek() != ':' {
			return nil, errJSON
		}
		r.at++
		r.space()
		value, err := r.value(depth + 1)
		if err != nil {
			return nil, err
		}
		out.Set(key, value)
		r.space()
		switch r.peek() {
		case '}':
			r.at++
			return out, nil
		case ',':
			r.at++
			r.space()
		default:
			return nil, errJSON
		}
	}
}

func (r *reader) list(depth int) (any, error) {
	out := []any{}
	r.at++
	r.space()
	if r.peek() == ']' {
		r.at++
		return out, nil
	}
	for {
		value, err := r.value(depth + 1)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
		r.space()
		switch r.peek() {
		case ']':
			r.at++
			return out, nil
		case ',':
			r.at++
			r.space()
		default:
			return nil, errJSON
		}
	}
}

func (r *reader) digits() int {
	start := r.at
	for r.at < len(r.text) && r.text[r.at] >= '0' && r.text[r.at] <= '9' {
		r.at++
	}
	return r.at - start
}

func (r *reader) number() (any, error) {
	start, whole := r.at, true
	if r.peek() == '-' {
		r.at++
	}
	if r.peek() == '0' {
		r.at++
	} else if r.digits() == 0 {
		return nil, errJSON
	}
	if end := r.at; r.peek() == '.' {
		r.at++
		if whole = r.digits() == 0; whole {
			r.at = end
		}
	}
	if end := r.at; r.peek() == 'e' || r.peek() == 'E' {
		r.at++
		if r.peek() == '-' || r.peek() == '+' {
			r.at++
		}
		if r.digits() == 0 {
			r.at = end
		} else {
			whole = false
		}
	}
	text := r.text[start:r.at]
	if !whole {
		value, _ := strconv.ParseFloat(text, 64) // out of range is infinite, as in Python
		return value, nil
	}
	if value, err := strconv.ParseInt(text, 10, 64); err == nil {
		return value, nil
	}
	if len(strings.TrimPrefix(text, "-")) > digits {
		return nil, errJSON
	}
	value, _ := new(big.Int).SetString(text, 10)
	return value, nil
}

func (r *reader) hex() (rune, bool) {
	if r.at+4 > len(r.text) {
		return 0, false
	}
	var out rune
	for _, c := range []byte(r.text[r.at : r.at+4]) {
		switch {
		case c >= '0' && c <= '9':
			c -= '0'
		case c >= 'a' && c <= 'f':
			c -= 'a' - 10
		case c >= 'A' && c <= 'F':
			c -= 'A' - 10
		default:
			return 0, false
		}
		out = out<<4 | rune(c)
	}
	r.at += 4
	return out, true
}

func (r *reader) string() (string, error) {
	var out strings.Builder
	for {
		stop := strings.IndexAny(r.text[r.at:], `"\`)
		if stop < 0 {
			return "", errJSON
		}
		out.WriteString(strings.ToValidUTF8(r.text[r.at:r.at+stop], "\uFFFD"))
		r.at += stop + 1
		if r.text[r.at-1] == '"' {
			return out.String(), nil
		}
		c := r.peek()
		r.at++
		switch c {
		case '"', '\\', '/':
			out.WriteByte(c)
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'u':
			char, good := r.hex()
			if !good {
				return "", errJSON
			}
			if char >= 0xD800 && char < 0xDC00 && strings.HasPrefix(r.text[r.at:], `\u`) {
				before := r.at
				r.at += 2
				second, good := r.hex()
				if good && second >= 0xDC00 && second < 0xE000 {
					char = (char-0xD800)<<10 + second - 0xDC00 + 0x10000
				} else {
					r.at = before
				}
			}
			if r.halves && char >= 0xD800 && char < 0xE000 {
				out.Write([]byte{0xED, 0x80 | byte(char>>6&0x3F), 0x80 | byte(char&0x3F)})
				continue
			}
			out.WriteRune(char) // half a pair is written as U+FFFD
		default:
			return "", errJSON
		}
	}
}

// ---- writing --------------------------------------------------------------------------------------------------------

// Valuer is for types that are written as something else: an *Object, a string, a list.
type Valuer interface{ JSONValue() any }

// Dumps gives the same bytes as json.dumps(value, ensure_ascii=ascii). A plain Go map is written with sorted keys.
func Dumps(value any, ascii bool) string {
	w := writer{ascii: ascii, indent: -1}
	w.value(value, 0)
	return string(w.out)
}

// DumpsIndent is json.dumps(value, indent=indent).
func DumpsIndent(value any, indent int) string {
	w := writer{ascii: true, indent: indent}
	w.value(value, 0)
	return string(w.out)
}

type writer struct {
	out    []byte
	ascii  bool
	indent int // -1: all on one line
}

func (w *writer) line(level int) {
	if w.indent >= 0 {
		w.out = append(w.out, '\n')
		w.out = append(w.out, strings.Repeat(" ", w.indent*level)...)
	}
}

func (w *writer) comma() {
	w.out = append(w.out, ',')
	if w.indent < 0 {
		w.out = append(w.out, ' ')
	}
}

func (w *writer) value(value any, level int) {
	switch v := value.(type) {
	case nil:
		w.out = append(w.out, "null"...)
	case string:
		w.string(v)
	case bool:
		w.out = strconv.AppendBool(w.out, v)
	case int:
		w.out = strconv.AppendInt(w.out, int64(v), 10)
	case int64:
		w.out = strconv.AppendInt(w.out, v, 10)
	case *big.Int:
		w.out = v.Append(w.out, 10)
	case float64:
		w.out = append(w.out, Float(v)...)
	case *Object:
		if v == nil {
			w.out = append(w.out, "null"...)
			return
		}
		w.object(v.keys, v.Get, level)
	case Valuer:
		w.value(v.JSONValue(), level)
	default:
		w.other(reflect.ValueOf(value), level)
	}
}

func (w *writer) other(v reflect.Value, level int) {
	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		if v.Len() == 0 {
			w.out = append(w.out, "[]"...)
			return
		}
		w.out = append(w.out, '[')
		for i := range v.Len() {
			if i > 0 {
				w.comma()
			}
			w.line(level + 1)
			w.value(v.Index(i).Interface(), level+1)
		}
		w.line(level)
		w.out = append(w.out, ']')
	case reflect.Map:
		keys := []string{}
		for _, key := range v.MapKeys() {
			keys = append(keys, key.String())
		}
		sort.Strings(keys)
		w.object(keys, func(key string) any {
			return v.MapIndex(reflect.ValueOf(key).Convert(v.Type().Key())).Interface()
		}, level)
	case reflect.Pointer:
		if v.IsNil() {
			w.out = append(w.out, "null"...)
			return
		}
		w.value(v.Elem().Interface(), level)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		w.out = strconv.AppendInt(w.out, v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		w.out = strconv.AppendUint(w.out, v.Uint(), 10)
	case reflect.String:
		w.string(v.String())
	case reflect.Bool:
		w.out = strconv.AppendBool(w.out, v.Bool())
	case reflect.Float32, reflect.Float64:
		w.out = append(w.out, Float(v.Float())...)
	default:
		panic("py.Dumps: cannot write a " + v.Type().String())
	}
}

func (w *writer) object(keys []string, get func(string) any, level int) {
	if len(keys) == 0 {
		w.out = append(w.out, "{}"...)
		return
	}
	w.out = append(w.out, '{')
	for i, key := range keys {
		if i > 0 {
			w.comma()
		}
		w.line(level + 1)
		w.string(key)
		w.out = append(w.out, ": "...)
		w.value(get(key), level+1)
	}
	w.line(level)
	w.out = append(w.out, '}')
}

func (w *writer) escape(unit rune) {
	const hex = "0123456789abcdef"
	w.out = append(w.out, '\\', 'u', hex[unit>>12&15], hex[unit>>8&15], hex[unit>>4&15], hex[unit&15])
}

func (w *writer) string(text string) {
	w.out = append(w.out, '"')
	for _, char := range text {
		switch {
		case char == '"' || char == '\\':
			w.out = append(w.out, '\\', byte(char))
		case char == '\n':
			w.out = append(w.out, `\n`...)
		case char == '\r':
			w.out = append(w.out, `\r`...)
		case char == '\t':
			w.out = append(w.out, `\t`...)
		case char == '\b':
			w.out = append(w.out, `\b`...)
		case char == '\f':
			w.out = append(w.out, `\f`...)
		case char < 0x20 || w.ascii && char > 0x7e && char < 0x10000:
			w.escape(char)
		case w.ascii && char >= 0x10000:
			w.escape(0xD800 + (char-0x10000)>>10)
			w.escape(0xDC00 + (char-0x10000)&0x3FF)
		default:
			w.out = utf8.AppendRune(w.out, char)
		}
	}
	w.out = append(w.out, '"')
}

// Float is the text json.dumps and repr give a float.
func Float(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	if size := math.Abs(f); size != 0 && (size < 1e-4 || size >= 1e16) {
		return strconv.FormatFloat(f, 'e', -1, 64)
	}
	text := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}
