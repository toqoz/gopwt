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
		return b.format(b.binary(), false)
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

// Choose the representation for both operands before calculating edits.
func diffValues(want, got any) (string, string) {
	// Only compare messages to other messages. For matching messages or
	// a typed constant on one side, show the underlying values instead.
	left, leftErr := want.(errorValue)
	right, rightErr := got.(errorValue)
	if leftErr && rightErr && left.text != right.text {
		return left.text, right.text
	}
	if leftErr {
		want = left.raw
	}
	if rightErr {
		got = right.raw
	}

	if a, ok := asBytes(want); ok {
		if b, ok := asBytes(got); ok {
			binary := a.binary() || b.binary()
			return a.format(binary, true), b.format(binary, true)
		}
	}
	return formatValueForDiff(want), formatValueForDiff(got)
}

func diff(want any, wantExpr string, got any, gotExpr string, color bool) string {
	a, b := diffValues(want, got)
	if _, left := want.(errorValue); left && a == b {
		if _, right := got.(errorValue); right {
			return fmt.Sprintf("%s and %s are different errors with the same error message.\n", gotExpr, wantExpr)
		}
	}

	// Addresses are identifiers. A character diff of their hex digits
	// would show incidental similarities that vary between executions.
	_, wantAddress := want.(address)
	_, gotAddress := got.(address)
	multiline := wantAddress || gotAddress
	if (!utf8.ValidString(a) || !utf8.ValidString(b)) && !strings.Contains(a, "\n") && !strings.Contains(b, "\n") {
		// Keep short byte escapes together instead of highlighting one hex digit.
		a, b = strconv.Quote(a), strconv.Quote(b)
		multiline = true
	} else if needsEscape(a) || needsEscape(b) {
		a, b = escapeLines(a), escapeLines(b)
	}

	diffs := charaDiff(a, b)
	eql := "%s"
	ins := "{+%s+}"
	del := "[-%s-]"

	total := map[diffmatchpatch.Operation]int{
		diffmatchpatch.DiffEqual:  0,
		diffmatchpatch.DiffInsert: 0,
		diffmatchpatch.DiffDelete: 0,
	}

	for _, d := range diffs {
		total[d.Type] += len(d.Text)
		if d.Type == diffmatchpatch.DiffInsert || d.Type == diffmatchpatch.DiffDelete {
			// if diffs have a multiline chara-diff, use line-diff instead of it
			if strings.Contains(strings.TrimSuffix(d.Text, "\n"), "\n") {
				multiline = true
				break
			}
		}
	}
	// Use a line diff if over 20% of the text changed.
	changes := total[diffmatchpatch.DiffInsert] + total[diffmatchpatch.DiffDelete]
	if float64(changes)/float64(changes+total[diffmatchpatch.DiffEqual]) > 0.2 {
		multiline = true
	}

	ret := ""
	ret += fmt.Sprintf("--- [%s] %s\n", typeName(want), wantExpr)
	ret += fmt.Sprintf("+++ [%s] %s\n", typeName(got), gotExpr)
	ret += "@@ -1," + strconv.Itoa(strings.Count(a, "\n")+1) + " +1," + strconv.Itoa(strings.Count(b, "\n")+1) + "@@\n"
	if multiline {
		diffs = lineDiff(a, b)
		eql = " %s"
		ins = "+%s"
		del = "-%s"
	}
	if color {
		ins = "\x1b[32m" + ins + "\x1b[39m"
		del = "\x1b[31m" + del + "\x1b[39m"
	}
	if multiline {
		// End the line after the color reset, so the next line starts clean.
		eql += "\n"
		ins += "\n"
		del += "\n"
	}
	for _, d := range diffs {
		var format string
		switch d.Type {
		case diffmatchpatch.DiffInsert:
			format = ins
		case diffmatchpatch.DiffDelete:
			format = del
		case diffmatchpatch.DiffEqual:
			format = eql
		}
		ret += fmt.Sprintf(format, d.Text)
	}

	return ret
}

func charaDiff(a, b string) []diffmatchpatch.Diff {
	dmp := diffmatchpatch.New()
	return dmp.DiffMain(a, b, true)
}
func lineDiff(a, b string) []diffmatchpatch.Diff {
	dmp := diffmatchpatch.New()
	a, b, c := dmp.DiffLinesToChars(a, b)
	diffs := dmp.DiffMain(a, b, false)
	lineDiffs := dmp.DiffCharsToLines(diffs, c)

	result := []diffmatchpatch.Diff{}
	for _, ld := range lineDiffs {
		for _, l := range strings.Split(strings.TrimSuffix(ld.Text, "\n"), "\n") {
			result = append(result, diffmatchpatch.Diff{Text: l, Type: ld.Type})
		}
	}
	return result
}
