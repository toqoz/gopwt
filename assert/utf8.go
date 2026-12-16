package assert

import (
	"strings"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// The diff engine operates on runes and would replace all malformed bytes
// with U+FFFD. Give each distinct bad byte one unused rune for this comparison,
// then restore the original bytes before deciding how to display the edits.
func charaDiff(a, b string) []diffmatchpatch.Diff {
	dmp := diffmatchpatch.New()
	if utf8.ValidString(a) && utf8.ValidString(b) {
		return dmp.DiffMain(a, b, true)
	}
	const first = 0xe000 // start of the private use area, past the surrogate range
	used := make(map[rune]bool)
	for _, s := range []string{a, b} {
		for _, r := range s {
			if r >= first {
				used[r] = true
			}
		}
	}
	var tokens [256]rune
	original := make(map[rune]byte)
	next := rune(first)
	encode := func(s string) ([]rune, bool) {
		result := make([]rune, 0, len(s))
		for len(s) > 0 {
			r, n := utf8.DecodeRuneInString(s)
			if r == utf8.RuneError && n == 1 {
				bad := s[0]
				if tokens[bad] == 0 {
					for used[next] {
						next++
					}
					if next > utf8.MaxRune {
						return nil, false
					}
					tokens[bad] = next
					original[next] = bad
					next++
				}
				r = tokens[bad]
			}
			result = append(result, r)
			s = s[n:]
		}
		return result, true
	}
	x, okA := encode(a)
	y, okB := encode(b)
	if !okA || !okB {
		// No free marker. Show the full replacement without conflating bytes.
		return []diffmatchpatch.Diff{{Type: diffmatchpatch.DiffDelete, Text: a}, {Type: diffmatchpatch.DiffInsert, Text: b}}
	}
	edits := dmp.DiffMainRunes(x, y, true)
	for i, edit := range edits {
		var text strings.Builder
		for _, r := range edit.Text {
			if bad, ok := original[r]; ok {
				text.WriteByte(bad)
			} else {
				text.WriteRune(r)
			}
		}
		edits[i].Text = text.String()
	}
	return edits
}
