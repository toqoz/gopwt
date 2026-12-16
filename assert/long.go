package assert

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"
)

const maxTextWidth = 120

type preview string

func (p preview) GoString() string { return string(p) }

// diagramPreview only replaces the diagram's copy of a captured value.
// Measure what will be printed. The length in the summary is still in bytes.
func diagramPreview(value any, compared bool) any {
	text, ok := asString(value)
	if b, bytes := asBytes(value); bytes {
		if b.binary() {
			// A hex byte and separator use at least five columns.
			n := len(b.data)
			if n <= maxTextWidth/5 && len(fmt.Sprintf("%#v", b.data)) <= maxTextWidth {
				return value
			}
			if compared {
				return summary(b.typ, n)
			}
			hex := func(p []byte) string {
				return strings.TrimSuffix(strings.TrimPrefix(fmt.Sprintf("%#v", p), "[]byte{"), "}")
			}
			return summary(b.typ+"{"+hex(b.data[:4])+", …, "+hex(b.data[n-4:])+"}", n)
		}
		text = string(b.data)
	} else if !ok {
		return value
	}
	quoted := strconv.Quote(text)
	content := quoted[1 : len(quoted)-1]
	if runewidth.StringWidth(content) <= maxTextWidth {
		return value
	}
	typ := typeName(value)
	if compared {
		return summary(typ, len(text))
	}
	sample := `"` + excerpt(content, 48, 48) + `"`
	if typ != "string" {
		sample = typ + "(" + sample + ")"
	}
	return summary(sample, len(text))
}

func summary(label string, n int) preview {
	return preview(fmt.Sprintf("%s (%d bytes)", label, n))
}

func excerpt(s string, head, tail int) string {
	left := len(runewidth.Truncate(s, head, ""))
	right := len(s) - len(runewidth.TruncatePrefix(s, tail, ""))
	// An escape such as \x00 or \u3000 occupies several columns but
	// represents one value. Never leave either cut inside the escape.
	for i := 0; i < right; {
		n := strings.IndexByte(s[i:right], '\\')
		if n < 0 {
			break
		}
		i += n
		_, _, rest, err := strconv.UnquoteChar(s[i:], '"')
		if err != nil {
			i++
			continue
		}
		end := len(s) - len(rest)
		if i < left && left < end {
			left = i
		}
		if end > right {
			right = end
		}
		i = end
	}
	return s[:left] + "…" + s[right:]
}

// Leave context next to each edit. A leading span only needs its tail,
// and a trailing span only needs its head.
func diffContext(text string, before, after bool) string {
	if runewidth.StringWidth(text) <= maxTextWidth || !before && !after {
		return text
	}
	head, tail := 0, 0
	if before {
		head = 40
	}
	if after {
		tail = 40
	}
	return excerpt(text, head, tail)
}
