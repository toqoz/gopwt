package assert

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/k0kubun/pp/v3"
	"github.com/sergi/go-diff/diffmatchpatch"
)

func formatValueForDiff(a any) string {
	if s, ok := asString(a); ok {
		return s
	}
	if b, ok := asBytes(a); ok {
		return b.format(b.binary())
	}
	switch v := a.(type) {
	case constantValue:
		if s, err := strconv.Unquote(v.repr); err == nil {
			return s
		}
		return v.repr
	case address:
		return v.GoString()
	case fmt.Formatter, fmt.GoStringer:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.String || isByteSlice(rv) {
			return fmt.Sprintf("%#v", v)
		}
	}
	// pp prints floats with six decimal places. Preserve enough digits
	// to distinguish adjacent representable values, including named types.
	v := reflect.ValueOf(a)
	if v.Kind() == reflect.Float32 || v.Kind() == reflect.Float64 {
		return strconv.FormatFloat(v.Float(), 'g', -1, v.Type().Bits())
	}
	printer := pp.New()
	printer.SetColoringEnabled(false)
	return printer.Sprint(a)
}

func typeName(v any) string {
	if e, ok := v.(errorValue); ok {
		return e.typ
	}
	if _, ok := v.([]byte); ok {
		return "[]byte"
	}
	if a, ok := v.(address); ok {
		v = a.ptr
	}
	if c, ok := v.(constantValue); ok {
		return c.typ
	}
	return fmt.Sprintf("%T", v)
}

type diffMode uint8

const (
	valueDiff diffMode = iota
	textBytesDiff
	byteReplacement
)

// Choose the representation for both operands before calculating edits.
func diffValues(want, got any) (a, b string, mode diffMode) {
	// Only compare messages to other messages. For matching messages or
	// a typed constant on one side, show the underlying values instead.
	left, leftErr := want.(errorValue)
	right, rightErr := got.(errorValue)
	if leftErr && rightErr && left.text != right.text {
		return left.text, right.text, valueDiff
	}
	if leftErr {
		want = left.raw
	}
	if rightErr {
		got = right.raw
	}

	if a, ok := asBytes(want); ok {
		if b, ok := asBytes(got); ok {
			if len(a.data) == 0 || len(b.data) == 0 {
				return a.replacement(), b.replacement(), byteReplacement
			}
			if a.binary() || b.binary() {
				return a.format(true), b.format(true), valueDiff
			}
			return string(a.data), string(b.data), textBytesDiff
		}
	}
	return formatValueForDiff(want), formatValueForDiff(got), valueDiff
}

func diff(want any, wantExpr string, got any, gotExpr string, color bool) string {
	a, b, mode := diffValues(want, got)
	if _, left := want.(errorValue); left && a == b {
		if _, right := got.(errorValue); right {
			return fmt.Sprintf("%s and %s are different errors with the same error message.\n", gotExpr, wantExpr)
		}
	}

	var out strings.Builder
	fmt.Fprintf(&out, "--- [%s] %s\n+++ [%s] %s\n", typeName(want), wantExpr, typeName(got), gotExpr)
	if a == b && typeName(want) != typeName(got) && (mode == textBytesDiff || sameStringText(want, got)) {
		out.WriteString("Different types with the same text.\n")
		return out.String()
	}
	if mode != byteReplacement && useHunks(a, b) {
		out.WriteString(renderHunks(a, b, color))
		return out.String()
	}
	fmt.Fprintf(&out, "@@ -1,%d +1,%d @@\n", strings.Count(a, "\n")+1, strings.Count(b, "\n")+1)

	if mode == byteReplacement {
		// An empty slice has no content to match. Its label must never
		// match actual text, even a line containing exactly "[]byte{}".
		for _, change := range []diffmatchpatch.Diff{
			{Type: diffmatchpatch.DiffDelete, Text: a},
			{Type: diffmatchpatch.DiffInsert, Text: b},
		} {
			for line := range strings.SplitSeq(change.Text, "\n") {
				writeEdits(&out, []diffmatchpatch.Diff{{Type: change.Type, Text: line}}, true, color)
			}
		}
		return out.String()
	}

	byLine := wholeValue(want) || wholeValue(got)
	var edits []diffmatchpatch.Diff
	if !byLine {
		edits = charaDiff(a, b)
		byLine = preferLines(edits)
	}
	if byLine {
		edits = lineEdits(a, b)
	}
	displayEdits(edits, byLine)
	if byLine {
		for i := range edits {
			edits[i].Text = strings.TrimSuffix(edits[i].Text, "\n")
		}
	}
	if byLine && !strings.ContainsAny(a, "\"\n") && !strings.ContainsAny(b, "\"\n") {
		// Add literal notation after matching whole, single-line values.
		// Leave quotes and paths in structured text alone.
		typed := mode == textBytesDiff && !strings.Contains(a, `\`) && !strings.Contains(b, `\`)
		if typed || !utf8.ValidString(a) || !utf8.ValidString(b) {
			for i, d := range edits {
				text := `"` + d.Text + `"`
				if typed {
					v := want
					if d.Type == diffmatchpatch.DiffInsert {
						v = got
					}
					text = typeName(v) + "(" + text + ")"
				}
				edits[i].Text = text
			}
		}
	}
	writeEdits(&out, edits, byLine, color)
	return out.String()
}

// Addresses have incidental similarities. Keep floating-point values
// intact too, so each operand can be read with its full precision.
func wholeValue(v any) bool {
	switch x := v.(type) {
	case address:
		return true
	case constantValue:
		return x.typ == "float32" || x.typ == "float64"
	}
	k := reflect.ValueOf(v).Kind()
	return k == reflect.Float32 || k == reflect.Float64
}

// Prefer whole lines when edits span lines or change over 20% of either operand.
func preferLines(edits []diffmatchpatch.Diff) bool {
	counts := make(map[diffmatchpatch.Operation]int)
	for _, edit := range edits {
		if edit.Type != diffmatchpatch.DiffEqual && strings.Contains(strings.TrimSuffix(edit.Text, "\n"), "\n") {
			return true
		}
		counts[edit.Type] += utf8.RuneCountInString(edit.Text)
	}
	return max(counts[diffmatchpatch.DiffDelete], counts[diffmatchpatch.DiffInsert])*4 > counts[diffmatchpatch.DiffEqual]
}

// Matching is complete. A byte such as 0xb1 can no longer share its last
// digit with the literal "1". A line diff can group several deletions
// before all insertions, so check for collisions across the whole group.
func displayEdits(edits []diffmatchpatch.Diff, byLine bool) {
	for len(edits) > 0 {
		if edits[0].Type == diffmatchpatch.DiffEqual {
			edits[0].Text = displayText(edits[0].Text, false)
			edits = edits[1:]
			continue
		}
		n := 1
		for n < len(edits) && edits[n].Type != diffmatchpatch.DiffEqual {
			n++
		}
		if byLine {
			displayLineChanges(edits[:n])
		} else {
			displayChanges(edits[:n], displayChange)
		}
		edits = edits[n:]
	}
}

// A single edit can introduce new lines within a replacement block.
// Indentation after the line break belongs to the inserted or removed text.
func displayChange(s string) string {
	head, rest, multiline := strings.Cut(s, "\n")
	if !multiline || rest == "" {
		return displayText(s, true)
	}
	return displayText(head, true) + "\n" + displayContent(rest)
}

// Only protect literal backslashes if distinct inputs would otherwise
// render identically, for example a bad byte and the four characters \xff.
func displayChanges(group []diffmatchpatch.Diff, render func(string) string) {
	// Most edits have no literal escapes. Render those directly.
	var check bool
	for _, e := range group {
		if strings.Contains(e.Text, `\`) {
			check = true
			break
		}
	}
	if !check || len(group) == 1 {
		for i, e := range group {
			group[i].Text = render(e.Text)
		}
		return
	}
	type source struct {
		raw       string
		ambiguous bool
	}
	seen := make(map[string]source)
	for _, edit := range group {
		text := render(edit.Text)
		prev, ok := seen[text]
		seen[text] = source{edit.Text, prev.ambiguous || (ok && prev.raw != edit.Text)}
	}
	for i, edit := range group {
		text := render(edit.Text)
		if seen[text].ambiguous {
			text = render(strings.ReplaceAll(edit.Text, `\`, `\\`))
		}
		group[i].Text = text
	}
}

func writeEdits(out *strings.Builder, edits []diffmatchpatch.Diff, byLine, color bool) {
	eql, ins, del := "%s", "{+%s+}", "[-%s-]"
	if byLine {
		eql, ins, del = " %s", "+%s", "-%s"
	}
	if color {
		ins = "\x1b[32m" + ins + "\x1b[39m"
		del = "\x1b[31m" + del + "\x1b[39m"
	}
	if byLine {
		// End the line after the color reset, so the next line starts clean.
		eql += "\n"
		ins += "\n"
		del += "\n"
	}
	for i, d := range edits {
		var format string
		switch d.Type {
		case diffmatchpatch.DiffInsert:
			format = ins
		case diffmatchpatch.DiffDelete:
			format = del
		case diffmatchpatch.DiffEqual:
			format = eql
			if !byLine {
				d.Text = diffContext(d.Text, i > 0, i+1 < len(edits))
			}
		}
		fmt.Fprintf(out, format, d.Text)
	}
}

func sameStringText(a, b any) bool {
	_, left := asString(a)
	_, right := asString(b)
	return left && right
}
