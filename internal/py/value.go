package py

import (
	"fmt"
	"strings"
)

// Str is str(value) of a value that came from JSON. A model without a schema puts numbers and lists where text belongs.
func Str(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return reprOf(value)
}

func reprOf(value any) string {
	switch v := value.(type) {
	case nil:
		return "None"
	case bool:
		if v {
			return "True"
		}
		return "False"
	case string:
		return Repr(v)
	case float64:
		switch text := Float(v); text {
		case "Infinity", "-Infinity":
			return strings.ToLower(strings.TrimSuffix(text, "inity"))
		case "NaN":
			return "nan"
		default:
			return text
		}
	case []any:
		parts := make([]string, len(v))
		for n, one := range v {
			parts[n] = reprOf(one)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Object:
		var parts []string
		for _, key := range v.Keys() {
			parts = append(parts, Repr(key)+": "+reprOf(v.Get(key)))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(value)
}

// Truthy is bool(value) of a value that came from JSON.
func Truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int:
		return v != 0
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case *Object:
		return v.Len() > 0
	}
	return true
}
