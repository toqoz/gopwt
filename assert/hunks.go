package assert

import (
	"fmt"
	"slices"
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
	return splitLines(dmp.DiffCharsToLines(dmp.DiffMainRunes(x, y, false), lines))
}

func splitLines(edits []diffmatchpatch.Diff) []diffmatchpatch.Diff {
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
	shown := slices.Clone(lines)
	displayLines(lines, shown)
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
		writeHunk(&out, part, shown[h.start:h.end], color, showEnding)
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

func writeHunk(out *strings.Builder, lines, shown []diffmatchpatch.Diff, color, showEnding bool) {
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
		group, display := lines[:n], shown[:n]
		lines, shown = lines[n:], shown[n:]
		if edits := inlineReplacement(group); len(edits) > 0 {
			out.WriteByte(' ')
			displayEdits(edits, false)
			writeEdits(out, edits, false, color)
			out.WriteByte('\n')
			continue
		}
		for _, d := range display {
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
