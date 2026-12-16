package assert

import (
	"iter"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Even a single operand can contain both a tab and a literal \t on
// separate lines. Use the same collision check as for a two-sided diff.
func displayUnpaired(s string) string {
	if !strings.Contains(s, `\`) || !strings.Contains(s, "\n") {
		return displayContent(s)
	}
	lines := splitLines([]diffmatchpatch.Diff{{Type: diffmatchpatch.DiffInsert, Text: s}})
	displayEdits(lines, true)
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line.Text)
	}
	return out.String()
}

type spacing map[rune]bool

func (s spacing) keep(r rune) bool {
	if r == '\u200d' {
		return true
	}
	if len(s) == 0 {
		return contextualSpace(r)
	}
	return s[r]
}

// A field separator says nothing about how a block is indented.
// Trailing whitespace belongs to neither part and is always visible.
type lineStyle struct {
	indent, body spacing
}

func lineParts(s string) (indent, body, tail string) {
	text := strings.TrimRightFunc(s, unicode.IsSpace)
	body = strings.TrimLeftFunc(text, func(r rune) bool {
		return r == '\t' || unicode.Is(unicode.Zs, r)
	})
	return text[:len(text)-len(body)], body, s[len(text):]
}

func styleOf(lines []diffmatchpatch.Diff) lineStyle {
	style := lineStyle{spacing{}, spacing{}}
	for _, d := range lines {
		indent, body, _ := lineParts(d.Text)
		for _, r := range indent {
			style.indent[r] = true
		}
		for _, r := range body {
			if r != '\u200d' && contextualSpace(r) {
				style.body[r] = true
			}
		}
	}
	return style
}

func (other lineStyle) display(s string) string {
	indent, body, tail := lineParts(s)
	text := escapeText(indent, other.indent.keep) + escapeText(body, other.body.keep)
	if tail != "" {
		trailing := strings.TrimRight(tail, " ")
		text += displayText(trailing, true) + strings.Repeat(`\x20`, len(tail)-len(trailing))
	}
	return text
}

func visibleSpacing(s string) string {
	return strings.ReplaceAll(displayText(s, true), " ", `\x20`)
}

// Match indentation and separators independently within each replacement.
// Keep literal backslashes doubled until all generated escapes are known.
func displayLines(raw, shown []diffmatchpatch.Diff) {
	for i, d := range raw {
		line := strings.TrimSuffix(d.Text, "\n")
		shown[i].Text = strings.ReplaceAll(line, `\`, `\\`)
	}
	for i := 0; i < len(raw); {
		if raw[i].Type == diffmatchpatch.DiffEqual {
			shown[i].Text = displayText(shown[i].Text, false)
			i++
			continue
		}
		start := i
		for i < len(raw) && raw[i].Type == diffmatchpatch.DiffDelete {
			i++
		}
		split := i
		for i < len(raw) && raw[i].Type == diffmatchpatch.DiffInsert {
			i++
		}
		left, right := styleOf(shown[start:split]), styleOf(shown[split:i])
		for j := start; j < i; j++ {
			other := right
			if j >= split {
				other = left
			}
			shown[j].Text = other.display(shown[j].Text)
		}
	}
	distinguishLines(raw, shown)
	for i, d := range raw {
		if strings.HasSuffix(d.Text, "\n") {
			shown[i].Text += "\n"
		}
	}
}

// Yield each run of spaces and joiners with its byte offset.
func spacingRuns(s string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		start := -1
		for i, r := range s {
			if contextualSpace(r) {
				if start < 0 {
					start = i
				}
			} else if start >= 0 {
				if !yield(start, s[start:i]) {
					return
				}
				start = -1
			}
		}
		if start >= 0 {
			yield(start, s[start:])
		}
	}
}

// Fold runs of spaces to one column and ignore zero-width joiners. Keep
// leading indentation distinct from no indentation at all.
func spacingKey(s string) string {
	var out strings.Builder
	start := 0
	for i, run := range spacingRuns(s) {
		if run == " " {
			continue
		}
		out.WriteString(s[start:i])
		if strings.Trim(run, "\u200d") != "" {
			out.WriteByte(' ')
		}
		start = i + len(run)
	}
	if start == 0 {
		return s
	}
	out.WriteString(s[start:])
	return out.String()
}

// A uniform indent already shows its depth. Inspect the entire leading
// run, including joiners that would otherwise be invisible.
func uniformIndent(s string) (rune, string) {
	var unit rune
	for i, r := range s {
		if !contextualSpace(r) {
			return unit, s[i:]
		}
		if r == '\u200d' || (unit != 0 && r != unit) {
			return 0, s
		}
		unit = r
	}
	return unit, ""
}

func sameIndentStyle(lines []diffmatchpatch.Diff, ids []int) bool {
	unit, _ := uniformIndent(lines[ids[0]].Text)
	if unit == 0 {
		return false
	}
	for _, i := range ids[1:] {
		if r, _ := uniformIndent(lines[i].Text); r != unit {
			return false
		}
	}
	return true
}

// Only expose runs that differ. In a TSV row, the other delimiters can
// stay literal tabs even when a single field separator changes.
func distinguishSpacing(lines []diffmatchpatch.Diff, ids []int) bool {
	var changed bool
	// Index runs by the number of non-spacing bytes that precede them.
	// A missing joiner then leaves the remaining columns aligned.
	type match struct {
		run   string
		count int
	}
	keepIndent := sameIndentStyle(lines, ids)
	shared := map[int]match{}
	for _, i := range ids {
		spaces := 0
		for pos, run := range spacingRuns(lines[i].Text) {
			col := pos - spaces
			m := shared[col]
			if m.count == 0 || m.run == run {
				shared[col] = match{run, m.count + 1}
			}
			spaces += len(run)
		}
	}
	for _, i := range ids {
		s := lines[i].Text
		var out strings.Builder
		start, spaces := 0, 0
		for pos, run := range spacingRuns(s) {
			if !(pos == 0 && keepIndent) && shared[pos-spaces].count != len(ids) {
				out.WriteString(s[start:pos])
				out.WriteString(visibleSpacing(run))
				start = pos + len(run)
			}
			spaces += len(run)
		}
		if start != 0 {
			out.WriteString(s[start:])
			lines[i].Text = out.String()
			changed = true
		}
	}
	return changed
}

// Collect whole-line replacements across hunk boundaries. Keep every
// occurrence because either side may repeat a line.
type lineGroup struct {
	ids                       []int
	removed, added, different bool
}

func indexLines(groups map[string]lineGroup, raw, shown []diffmatchpatch.Diff, escapesOnly bool) {
	for i, d := range shown {
		// A context line never initiates a comparison, but its literal
		// text can be the next link in a chain of escape collisions.
		if escapesOnly {
			if !strings.Contains(d.Text, `\`) {
				continue
			}
		} else if d.Type == diffmatchpatch.DiffEqual {
			continue
		}
		key := spacingKey(d.Text)
		g := groups[key]
		if len(g.ids) > 0 {
			first := strings.TrimSuffix(raw[g.ids[0]].Text, "\n")
			other := strings.TrimSuffix(raw[i].Text, "\n")
			if escapesOnly {
				// Do not undo a visible depth change when checking escapes.
				a, x := uniformIndent(first)
				b, y := uniformIndent(other)
				g.different = g.different || a != b || x != y
			} else {
				g.different = g.different || first != other
			}
		}
		g.removed = g.removed || d.Type == diffmatchpatch.DiffDelete
		g.added = g.added || d.Type == diffmatchpatch.DiffInsert
		g.ids = append(g.ids, i)
		groups[key] = g
	}
}

func distinguishLines(raw, shown []diffmatchpatch.Diff) {
	groups := make(map[string]lineGroup)
	// An escaped run can match a line already escaped in another block.
	// Each changing pass removes at least one raw run and introduces none.
	for {
		indexLines(groups, raw, shown, false)
		changed := false
		for _, g := range groups {
			if g.removed && g.added && g.different && distinguishSpacing(shown, g.ids) {
				changed = true
			}
		}
		if !changed {
			break
		}
		clear(groups)
	}
	// Without literal backslashes there is no ambiguity between generated
	// escapes and literal text.
	for _, d := range raw {
		if strings.Contains(d.Text, `\`) {
			// Keep the doubled representation so that newly generated
			// escapes can also protect literals in unrelated lines.
			escaped := slices.Clone(shown)
			quoted := make([]bool, len(shown))
			// Each collision pass permanently quotes at least one more
			// line, so repeated protection must terminate.
			for {
				protectLiterals(escaped, shown, quoted)
				if !distinguishEscapes(raw, escaped, shown, quoted, groups) {
					return
				}
			}
		}
	}
}

// An escape can itself match a different line, e.g. a backslash,
// a zero-width joiner and the letter t. Recheck just those keys.
// A fully quoted line has no invisible spacing. Follow any chain
// of existing spellings, visiting each group at most once per pass.
func distinguishEscapes(raw, escaped, shown []diffmatchpatch.Diff, quoted []bool, groups map[string]lineGroup) bool {
	clear(groups)
	indexLines(groups, raw, shown, true)
	var pending []string
	for key, g := range groups {
		if g.removed && g.added && g.different {
			pending = append(pending, key)
		}
	}
	changed := false
	for len(pending) > 0 {
		key := pending[0]
		pending = pending[1:]
		g := groups[key]
		delete(groups, key)
		for _, i := range g.ids {
			if quoted[i] {
				continue
			}
			q := strconv.Quote(strings.TrimSuffix(raw[i].Text, "\n"))
			text := strings.ReplaceAll(q[1:len(q)-1], " ", `\x20`)
			escaped[i].Text, shown[i].Text, quoted[i] = text, text, true
			changed = true
			if _, exists := groups[text]; exists {
				pending = append(pending, text)
			}
		}
	}
	return changed
}

// Only retain doubled backslashes before an escape used in this report.
// For example, an actual tab and the text \t must stay distinct even
// when they occur in unrelated lines. Leave ordinary paths alone.
func protectLiterals(escaped, shown []diffmatchpatch.Diff, quoted []bool) {
	used := make(map[string]bool)
	for _, d := range escaped {
		s := d.Text
		for {
			i := strings.IndexByte(s, '\\')
			if i < 0 {
				break
			}
			token := firstEscape(s[i:])
			if token == "" {
				break
			}
			if token != `\\` {
				used[token] = true
			}
			s = s[i+len(token):]
		}
	}
	for i, d := range escaped {
		shown[i].Text = d.Text
		if quoted[i] || !strings.Contains(d.Text, `\\`) {
			continue
		}
		s := d.Text
		var out strings.Builder
		for {
			k := strings.Index(s, `\\`)
			if k < 0 {
				break
			}
			out.WriteString(s[:k])
			s = s[k:]
			rest := strings.TrimLeft(s, `\`)
			n := len(s) - len(rest)
			// An odd run ends in a generated escape. An even one is all
			// literal, so undo the doubling unless it could mimic one.
			if n%2 == 0 && !used[firstEscape(s[n-1:])] {
				n /= 2
			}
			out.WriteString(s[:n])
			s = rest
		}
		out.WriteString(s)
		shown[i].Text = out.String()
	}
}

func firstEscape(s string) string {
	_, _, tail, err := strconv.UnquoteChar(s, '"')
	if err != nil {
		return ""
	}
	return s[:len(s)-len(tail)]
}
