package assert

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Keep binary data and the distinction between nil and empty slices visible.
func formatBytes(b []byte) string {
	if len(b) == 0 || !utf8.Valid(b) {
		return fmt.Sprintf("%#v", b)
	}
	s := string(b)
	for _, r := range s {
		if !unicode.IsPrint(r) && r != '\t' && r != '\n' && r != '\r' {
			return fmt.Sprintf("%#v", b)
		}
	}
	return "[]byte(" + strconv.Quote(s) + ")"
}

// format draws one source line. Positions are one-based display columns.
// Each value gets the markers to its left as a prefix, including continuations.
func format(row []posValuePair) string {
	if len(row) == 0 {
		return ""
	}
	markers := []byte(strings.Repeat(" ", row[len(row)-1].pos))
	for _, v := range row {
		markers[v.pos-1] = '|'
	}
	var out strings.Builder
	out.Write(markers)
	out.WriteByte('\n')
	for i := len(row) - 1; i >= 0; i-- {
		v := row[i]
		if b, ok := v.value.([]byte); ok {
			// Keep the quoted byte literal intact, including escaped newlines.
			out.Write(markers[:v.pos-1])
			out.WriteString(formatBytes(b))
			out.WriteByte('\n')
			continue
		}
		value := fmt.Sprintf("%#v", v.value)
		for line := range strings.SplitSeq(value, "\\n") {
			out.Write(markers[:v.pos-1])
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func truncate(s string, width int, tail string) string {
	if width <= len(tail) {
		return tail
	}
	return runewidth.Truncate(s, width-len(tail), "") + tail
}
