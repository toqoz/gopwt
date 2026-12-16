package assert

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Quote each line separately. Keep real newlines for the diff and escape
// literal backslashes so a byte like 0xff cannot look like the text \xff.
func escapeLines(s string) string {
	var out strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		q := strconv.Quote(line)
		out.WriteString(q[1 : len(q)-1])
		out.WriteByte('\n')
	}
	return strings.TrimSuffix(out.String(), "\n")
}

func needsEscape(s string) bool {
	return !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool {
		return r != '\n' && !unicode.IsPrint(r)
	})
}

func asString(v any) (string, bool) {
	switch x := v.(type) {
	case constantValue:
		if strings.HasPrefix(x.repr, `"`) {
			s, err := strconv.Unquote(x.repr)
			return s, err == nil
		}
	case fmt.Formatter, fmt.GoStringer:
	default:
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.String {
			return rv.String(), true
		}
	}
	return "", false
}

type byteSlice struct {
	typ  string
	data []byte
}

func isByteSlice(v reflect.Value) bool {
	return v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[byte]()
}

func asBytes(v any) (byteSlice, bool) {
	switch v.(type) {
	case fmt.Formatter, fmt.GoStringer:
		// A custom representation may deliberately hide the contents.
		return byteSlice{}, false
	}
	rv := reflect.ValueOf(v)
	if !isByteSlice(rv) {
		return byteSlice{}, false
	}
	return byteSlice{typeName(v), rv.Bytes()}, true
}

// An occasional bad byte or control character is more useful in context.
// Use hex when at least half the input consists of such bytes.
func (b byteSlice) binary() bool {
	bad := 0
	for data := b.data; len(data) > 0; {
		r, n := utf8.DecodeRune(data)
		invalid := r == utf8.RuneError && n == 1
		if invalid || unicode.IsControl(r) && r != '\t' && r != '\r' && r != '\n' {
			bad += n
		}
		data = data[n:]
	}
	return bad > 0 && bad >= len(b.data)-bad
}

func (b byteSlice) format(binary, multiline bool) string {
	if len(b.data) == 0 || binary {
		return b.typ + strings.TrimPrefix(fmt.Sprintf("%#v", b.data), "[]byte")
	}
	s := string(b.data)
	if multiline {
		return b.typ + `("` + escapeLines(s) + `")`
	}
	return b.typ + "(" + strconv.Quote(s) + ")"
}
