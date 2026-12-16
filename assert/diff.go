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

func formatValueForDiff(a interface{}) string {
	switch v := a.(type) {
	case address:
		return v.GoString()
	case string:
		return v
	case []byte:
		return formatBytes(v)
	case constantValue:
		if s, err := strconv.Unquote(v.repr); err == nil {
			return s
		}
		return v.repr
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
	if a, ok := v.(address); ok {
		v = a.ptr
	}
	if c, ok := v.(constantValue); ok {
		return c.typ
	}
	return fmt.Sprintf("%T", v)
}

func diff(want any, wantExpr string, got any, gotExpr string, color bool) string {
	a := formatValueForDiff(want)
	b := formatValueForDiff(got)

	// Addresses are identifiers. A character diff of their hex digits
	// would show incidental similarities that vary between executions.
	_, wantAddress := want.(address)
	_, gotAddress := got.(address)
	multiline := wantAddress || gotAddress
	// The diff algorithm works on runes. Quote both sides before it can
	// collapse distinct invalid bytes to U+FFFD or confuse them with text
	// that literally contains a Go escape sequence.
	if !utf8.ValidString(a) || !utf8.ValidString(b) {
		a, b = strconv.Quote(a), strconv.Quote(b)
		multiline = true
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
