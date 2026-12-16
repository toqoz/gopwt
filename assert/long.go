package assert

import (
	"fmt"
	"reflect"
	"strconv"
	"unicode/utf8"
)

const maxTextBytes = 80

type preview string

func (p preview) GoString() string { return string(p) }

// diagramPreview only replaces the diagram's copy of a captured value.
func diagramPreview(value any, compared bool) any {
	var text, typ string
	switch v := value.(type) {
	case []byte:
		if len(v) <= maxTextBytes {
			return v
		}
		typ = "[]byte"
		if compared {
			return preview(fmt.Sprintf("[]byte (%d bytes)", len(v)))
		}
		if !utf8.Valid(v) {
			return preview(fmt.Sprintf("[]byte{% x … % x} (%d bytes)", v[:4], v[len(v)-4:], len(v)))
		}
		text = string(v)
	case constantValue:
		if len(v.repr) <= maxTextBytes || v.repr[0] != '"' {
			return value
		}
		text, _ = strconv.Unquote(v.repr)
		typ = v.typ
	case fmt.Formatter, fmt.GoStringer:
		// A custom %#v representation may deliberately hide the text.
		return v
	default:
		rv := reflect.ValueOf(value)
		if rv.Kind() != reflect.String || rv.Len() <= maxTextBytes {
			return value
		}
		text, typ = rv.String(), rv.Type().String()
	}
	if len(text) <= maxTextBytes {
		return value
	}
	if compared {
		return preview(fmt.Sprintf("%s (%d bytes)", typ, len(text)))
	}
	sample := strconv.Quote(excerpt(text, 12, 12))
	if typ != "string" {
		sample = typ + "(" + sample + ")"
	}
	return preview(fmt.Sprintf("%s (%d bytes)", sample, len(text)))
}

// Keep both cuts at rune boundaries. Callers leave a gap between the ends.
func excerpt(s string, head, tail int) string {
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	for tail > 0 && !utf8.RuneStart(s[len(s)-tail]) {
		tail--
	}
	return s[:head] + "…" + s[len(s)-tail:]
}

// Leave context next to each edit. A leading span only needs its tail,
// and a trailing span only needs its head.
func diffContext(text string, before, after bool) string {
	if len(text) <= maxTextBytes || !before && !after {
		return text
	}
	head, tail := 0, 0
	if before {
		head = 32
	}
	if after {
		tail = 32
	}
	return excerpt(text, head, tail)
}
