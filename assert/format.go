package assert

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
)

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
		var value string
		if b, ok := asBytes(v.value); ok {
			value = b.format(b.binary(), false)
		} else if s, ok := asString(v.value); ok {
			value = `"` + escapeLines(s) + `"`
		} else {
			value = fmt.Sprintf("%#v", v.value)
		}
		for line := range strings.SplitSeq(value, "\n") {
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
