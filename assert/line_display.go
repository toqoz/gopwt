package assert

import (
	"strings"
	"unicode"
	"unicode/utf8"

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
	return joinLines(lines)
}

// Keep the originals for line matching, inline replacements and collision
// detection. Only the presentation copy is modified.
func displayLines(raw, shown []diffmatchpatch.Diff) {
	for i := 0; i < len(raw); {
		if raw[i].Type == diffmatchpatch.DiffEqual {
			shown[i].Text = displayText(raw[i].Text, false)
			i++
			continue
		}
		start := i
		for i < len(raw) && raw[i].Type != diffmatchpatch.DiffEqual {
			i++
		}
		var before, after string
		if start > 0 {
			before = raw[start-1].Text
		}
		if i < len(raw) {
			after = raw[i].Text
		}
		displayLineChanges(shown[start:i], before, after)
	}
	distinguishLines(raw, shown)
}

// Indentation is a property of the block. A tab used for indentation on
// both sides stays a tab at every depth, regardless of character alignment.
// A tab inside a field does not count as indentation.
func indentation(s string) string {
	i := strings.IndexFunc(s, func(r rune) bool { return r != '\t' && !unicode.Is(unicode.Zs, r) })
	if i < 0 || s[i:] == "\n" || s[i:] == "\r\n" {
		return "" // whitespace-only line
	}
	return s[:i]
}

func indentStyle(lines []diffmatchpatch.Diff) map[rune]bool {
	style := make(map[rune]bool)
	for _, line := range lines {
		for _, r := range indentation(line.Text) {
			style[r] = true
		}
	}
	return style
}

func displayIndent(s string, other map[rune]bool) string {
	var out strings.Builder
	start := 0
	for i, r := range s {
		if r == ' ' || other[r] {
			continue
		}
		out.WriteString(s[start:i])
		out.WriteString(displayText(string(r), true))
		start = i + utf8.RuneLen(r)
	}
	if start == 0 {
		return s
	}
	out.WriteString(s[start:])
	return out.String()
}

func displayLineChanges(group []diffmatchpatch.Diff, before, after string) {
	split := 0
	for split < len(group) && group[split].Type == diffmatchpatch.DiffDelete {
		split++
	}
	old, added := group[:split], group[split:]
	if len(old) == 0 || len(added) == 0 {
		for i, d := range group {
			group[i].Text = displayContent(d.Text)
		}
		return
	}
	left, right := indentStyle(old), indentStyle(added)
	// An unindented declaration can be replaced together with an extra
	// line of its body. Only borrow context when that side has no style.
	for _, style := range []map[rune]bool{left, right} {
		if len(style) == 0 {
			for _, r := range indentation(before) + indentation(after) {
				style[r] = true
			}
		}
	}
	prefixes := make([]string, len(group))
	for i, d := range group {
		// A whitespace-only line has no body to align.
		if strings.TrimSpace(d.Text) == "" {
			line := strings.TrimSuffix(d.Text, "\n")
			prefixes[i] = displayContent(line)
			group[i].Text = d.Text[len(line):]
			continue
		}
		indent := indentation(d.Text)
		group[i].Text = d.Text[len(indent):]
		other := right
		if i >= split {
			other = left
		}
		prefixes[i] = displayIndent(indent, other)
	}

	if matchBodySpacing(old, added) {
		edits := charaDiff(joinLines(old), joinLines(added))
		displayEdits(edits, false)
		restoreLines(old, edits, diffmatchpatch.DiffInsert)
		restoreLines(added, edits, diffmatchpatch.DiffDelete)
	} else {
		for i, d := range group {
			group[i].Text = displayText(d.Text, true)
		}
	}
	for i, d := range group {
		group[i].Text = prefixes[i] + showTrailingWhitespace(d.Text)
	}
}

// A second character diff is only useful for small blocks with possible
// matches inside the text. Bound its input instead of relying on a timer.
func matchBodySpacing(old, added []diffmatchpatch.Diff) bool {
	const budget = 1024
	size := 0
	for _, side := range [][]diffmatchpatch.Diff{old, added} {
		found := false
		for _, d := range side {
			size += len(d.Text)
			if size > budget {
				return false
			}
			if !found && strings.ContainsFunc(d.Text, func(r rune) bool { return r == '\\' || (r != ' ' && contextualSpace(r)) }) {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func showTrailingWhitespace(s string) string {
	line := strings.TrimSuffix(s, "\n")
	body := strings.TrimRightFunc(line, unicode.IsSpace)
	if len(body) == len(line) {
		return s
	}
	tail := displayText(line[len(body):], true)
	return body + strings.ReplaceAll(tail, " ", `\x20`) + s[len(line):]
}

func joinLines(lines []diffmatchpatch.Diff) string {
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line.Text)
	}
	return out.String()
}

// lineEdits retains every LF. Escaping changes only the text within a line.
func restoreLines(lines, edits []diffmatchpatch.Diff, skip diffmatchpatch.Operation) {
	var out strings.Builder
	for _, edit := range edits {
		if edit.Type != skip {
			out.WriteString(edit.Text)
		}
	}
	for line := range strings.SplitAfterSeq(out.String(), "\n") {
		if line != "" {
			lines[0].Text = line
			lines = lines[1:]
		}
	}
}

// Compare visible line bodies across the entire report, including separate
// hunks. Keep LF metadata out of the key. If doubling a literal backslash
// would collide with another line, protect that line too.
func distinguishLines(raw, shown []diffmatchpatch.Diff) {
	indices := make(map[string][]int)
	var conflicts []string
	for i, d := range shown {
		if !strings.Contains(d.Text, `\`) {
			continue
		}
		key := strings.TrimSuffix(d.Text, "\n")
		ids := indices[key]
		if len(ids) > 0 && strings.TrimSuffix(raw[i].Text, "\n") != strings.TrimSuffix(raw[ids[0]].Text, "\n") {
			conflicts = append(conflicts, key)
		}
		indices[key] = append(ids, i)
	}
	for len(conflicts) > 0 {
		key := conflicts[0]
		conflicts = conflicts[1:]
		ids := indices[key]
		delete(indices, key)
		for _, i := range ids {
			s := raw[i].Text
			if !strings.Contains(s, `\`) {
				continue
			}
			text := displayContent(strings.ReplaceAll(s, `\`, `\\`))
			shown[i].Text = text
			next := strings.TrimSuffix(text, "\n")
			if len(indices[next]) > 0 {
				conflicts = append(conflicts, next)
			}
		}
	}
}
