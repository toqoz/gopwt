package assert

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Quote each line separately so actual newlines in a diagram can be
// distinguished from a literal backslash followed by the letter n.
func quoteLines(s string) string {
	var out strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		q := strconv.Quote(line)
		out.WriteString(q[1 : len(q)-1])
		out.WriteByte('\n')
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// Keep spacing that is part of the content, including joiners in emoji.
func contextualSpace(r rune) bool {
	return r == '\t' || r == '\u200d' || unicode.Is(unicode.Zs, r)
}

// Report text uses the original punctuation and line breaks. Make tabs and
// spacing visible in edits, and never pass terminal controls through.
func displayText(s string, changed bool) string {
	if changed {
		return escapeText(s, nil)
	}
	return escapeText(s, contextualSpace)
}

func escapeText(s string, keep func(rune) bool) string {
	var out strings.Builder
	start := 0
	for i, r := range s {
		if r == '\n' || (r != utf8.RuneError && unicode.IsPrint(r)) {
			continue
		}
		if keep != nil && keep(r) {
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		out.WriteString(s[start:i])
		q := strconv.Quote(s[i : i+size])
		out.WriteString(q[1 : len(q)-1])
		start = i + size
	}
	if start == 0 {
		return s
	}
	out.WriteString(s[start:])
	return out.String()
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
// Use hex when at least a quarter of the input consists of such bytes.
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
	return bad > 0 && bad > (len(b.data)-1)/4
}

func (b byteSlice) format(binary bool) string {
	if len(b.data) == 0 || binary {
		return b.typ + strings.TrimPrefix(fmt.Sprintf("%#v", b.data), "[]byte")
	}
	return b.typ + "(" + strconv.Quote(string(b.data)) + ")"
}

// A line with no counterpart is content. Keep its indentation and
// separators, but expose trailing whitespace, including whitespace-only
// lines and empty fields at the end of a tab-separated row.
func displayContent(s string) string {
	var out strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		body := strings.TrimRightFunc(line, unicode.IsSpace)
		tail := displayText(line[len(body):], true)
		out.WriteString(displayText(body, false))
		out.WriteString(strings.ReplaceAll(tail, " ", `\x20`))
		out.WriteByte('\n')
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// Format each side independently when one slice is empty. Keep physical
// line breaks in text and let the line writer supply the final newline.
func (b byteSlice) replacement() string {
	if b.binary() || len(b.data) == 0 {
		return b.format(true)
	}
	s, ended := strings.CutSuffix(string(b.data), "\n")
	text := displayUnpaired(s)
	if !strings.ContainsAny(s, "\"\\\n") {
		if ended {
			text += `\n`
		}
		return b.typ + `("` + text + `")`
	}
	return text
}
