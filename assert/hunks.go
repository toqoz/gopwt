package assert

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/sergi/go-diff/diffmatchpatch"
)

const contextLines = 3

func useHunks(a, b string) bool {
	if strings.HasSuffix(a, "\n") != strings.HasSuffix(b, "\n") {
		return true
	}
	if !strings.Contains(a, "\n") && !strings.Contains(b, "\n") {
		return false
	}
	return strings.Count(a, "\n") > 2*contextLines || strings.Count(b, "\n") > 2*contextLines ||
		runewidth.StringWidth(a) > maxTextWidth || runewidth.StringWidth(b) > maxTextWidth
}

// Keep line endings until after matching, so a missing final LF is an edit.
func lineEdits(a, b string) []diffmatchpatch.Diff {
	dmp := diffmatchpatch.New()
	x, y, lines := dmp.DiffLinesToRunes(a, b)
	edits := dmp.DiffCharsToLines(dmp.DiffMainRunes(x, y, false), lines)
	var result []diffmatchpatch.Diff
	for _, edit := range edits {
		for line := range strings.SplitAfterSeq(edit.Text, "\n") {
			if line != "" {
				result = append(result, diffmatchpatch.Diff{Type: edit.Type, Text: line})
			}
		}
	}
	return result
}

func isContext(line diffmatchpatch.Diff) bool {
	return line.Type == diffmatchpatch.DiffEqual && strings.TrimSpace(line.Text) != ""
}

type hunk struct{ start, end int }

// Stop at blank lines. Include the start of a nearby paragraph even if
// its first line is just outside the usual context.
func hunks(lines []diffmatchpatch.Diff) []hunk {
	var result []hunk
	for i := 0; i < len(lines); {
		if lines[i].Type == diffmatchpatch.DiffEqual {
			i++
			continue
		}
		start := i
		for start > 0 && i-start < contextLines && isContext(lines[start-1]) {
			start--
		}
		for j := start; j >= 0 && i-j <= 2*contextLines; j-- {
			if j == 0 || !isContext(lines[j-1]) {
				start = j
				break
			}
		}
		for i < len(lines) && lines[i].Type != diffmatchpatch.DiffEqual {
			i++
		}
		end := i
		for end < len(lines) && end-i < contextLines && isContext(lines[end]) {
			end++
		}
		if n := len(result); n > 0 && start <= result[n-1].end {
			result[n-1].end = max(result[n-1].end, end)
		} else {
			result = append(result, hunk{start, end})
		}
	}
	return result
}

func renderHunks(a, b string, color bool) string {
	lines := lineEdits(a, b)
	var out strings.Builder
	oldLine, newLine, last := 1, 1, 0
	showEnding := strings.HasSuffix(a, "\n") != strings.HasSuffix(b, "\n")
	for _, h := range hunks(lines) {
		// Only unchanged lines can occur between hunks.
		oldLine += h.start - last
		newLine += h.start - last
		part := lines[h.start:h.end]
		oldCount, newCount := 0, 0
		for _, line := range part {
			if line.Type != diffmatchpatch.DiffInsert {
				oldCount++
			}
			if line.Type != diffmatchpatch.DiffDelete {
				newCount++
			}
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", hunkStart(oldLine, oldCount), oldCount, hunkStart(newLine, newCount), newCount)
		writeHunk(&out, part, color, showEnding)
		oldLine += oldCount
		newLine += newCount
		last = h.end
	}
	return out.String()
}

// An empty range begins immediately after the preceding line.
func hunkStart(line, count int) int {
	if count == 0 {
		return line - 1
	}
	return line
}

func writeHunk(out *strings.Builder, lines []diffmatchpatch.Diff, color, showEnding bool) {
	for len(lines) > 0 {
		line := lines[0]
		// Only pair an isolated replacement. Pairing unrelated lines in a
		// larger insertion or deletion can suggest a misleading match.
		n := 1
		if line.Type != diffmatchpatch.DiffEqual {
			for n < len(lines) && lines[n].Type != diffmatchpatch.DiffEqual {
				n++
			}
		}
		group := lines[:n]
		lines = lines[n:]
		if edits := inlineReplacement(group); len(edits) > 0 {
			out.WriteByte(' ')
			displayEdits(edits, false)
			writeEdits(out, edits, false, color)
			out.WriteByte('\n')
			continue
		}
		displayEdits(group, true)
		for _, d := range group {
			var ended bool
			d.Text, ended = strings.CutSuffix(d.Text, "\n")
			writeEdits(out, []diffmatchpatch.Diff{d}, true, color)
			if showEnding && !ended && d.Type != diffmatchpatch.DiffEqual {
				out.WriteString("\\ No newline at end of file\n")
			}
		}
	}
}

func inlineReplacement(group []diffmatchpatch.Diff) []diffmatchpatch.Diff {
	if len(group) != 2 || group[0].Type != diffmatchpatch.DiffDelete || group[1].Type != diffmatchpatch.DiffInsert {
		return nil
	}
	a, b := group[0].Text, group[1].Text
	if strings.HasSuffix(a, "\n") != strings.HasSuffix(b, "\n") {
		return nil
	}
	edits := charaDiff(strings.TrimSuffix(a, "\n"), strings.TrimSuffix(b, "\n"))
	common, changed := 0, 0
	for _, e := range edits {
		if e.Type == diffmatchpatch.DiffEqual {
			common += runewidth.StringWidth(e.Text)
		} else {
			changed += runewidth.StringWidth(e.Text)
		}
	}
	if common > 0 && common >= changed {
		return edits
	}
	return nil
}

// For a replacement, match raw characters within the block to find
// shared spacing. This affects only display, never the line alignment.
func displayLineChanges(group []diffmatchpatch.Diff) {
	split := 0
	for split < len(group) && group[split].Type == diffmatchpatch.DiffDelete {
		split++
	}
	old, added := group[:split], group[split:]
	switch {
	case len(old) == 0 || len(added) == 0:
		for i, d := range group {
			group[i].Text = displayContent(d.Text)
		}
		return
	case hasSpacing(old) && hasSpacing(added):
		edits := charaDiff(joinLines(old), joinLines(added))
		displayEdits(edits, false)
		restoreLines(old, edits, diffmatchpatch.DiffInsert)
		restoreLines(added, edits, diffmatchpatch.DiffDelete)
	default:
		displayChanges(group, displayChange)
	}
	// Inline markers already delimit added spaces. Whole lines have
	// no closing marker, so a run of final spaces would be invisible.
	displayChanges(group, func(s string) string {
		line := strings.TrimSuffix(s, "\n")
		body := strings.TrimRight(line, " ")
		if len(body) == len(line) {
			return s
		}
		return body + strings.Repeat(`\x20`, len(line)-len(body)) + s[len(line):]
	})
}

func hasSpacing(lines []diffmatchpatch.Diff) bool {
	for _, line := range lines {
		if strings.ContainsFunc(line.Text, func(r rune) bool { return r != ' ' && contextualSpace(r) }) {
			return true
		}
	}
	return false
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
