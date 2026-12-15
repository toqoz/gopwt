package translatedassert

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

// Recorder belongs to one evaluation of an assertion. Offsets count bytes in
// the original call, not hits. Short-circuited operands leave no record.
type Recorder struct {
	Location          string
	Source            string
	Got, Want         int
	gotExpr, wantExpr string
	values            []posValuePair
}

// Compare identifies the operands of == or reflect.DeepEqual.
func (r *Recorder) Compare(got int, gotExpr string, want int, wantExpr string) {
	r.Got, r.gotExpr = got, gotExpr
	r.Want, r.wantExpr = want, wantExpr
}

type constantValue struct{ typ, repr string }

func (c constantValue) GoString() string { return c.repr }

// Constant records the compiler's representation without converting the operand.
func (r *Recorder) Constant(offset int, typ, repr string) {
	r.Record(offset, constantValue{typ, repr})
}

// Literal keeps a literal for comparison without repeating it in the diagram.
func (r *Recorder) Literal(offset int, typ, repr string) {
	r.values = append(r.values, NewPosValuePair(offset, constantValue{typ, repr}, false, ""))
}

// Record saves a value without formatting it on the success path.
func (r *Recorder) Record(offset int, value any) {
	r.values = append(r.values, NewPosValuePair(offset, value, true, ""))
}

// OK reports a failed instrumented assertion.
func (r *Recorder) OK(t *testing.T, ok bool, messages ...string) {
	if !ok {
		t.Helper()
		header := "[FAIL Assertion]"
		if r.Location != "" {
			header += " " + r.Location
		}
		t.Error(header + "\n" + r.report(messages))
	}
}

// Require preserves assert.Require's error followed by Skip.
func (r *Recorder) Require(t *testing.T, ok bool, messages ...string) {
	if !ok {
		t.Helper()
		r.OK(t, ok, messages...)
		t.Skip("skip by gopwt/assert.Require")
	}
}

func (r *Recorder) report(messages []string) string {
	width, _, _ := term.GetSize(int(os.Stdout.Fd()))
	return r.render(messages, width, width > 0 && os.Getenv("NO_COLOR") == "")
}

func (r *Recorder) render(messages []string, width int, color bool) string {
	sort.Slice(r.values, func(i, j int) bool { return r.values[i].Pos < r.values[j].Pos })
	var out strings.Builder
	var got, want *posValuePair
	values := r.values
	start := 0
	display := func(s string) string { return strings.ReplaceAll(s, "\t", "    ") }
	for _, line := range strings.Split(r.Source, "\n") {
		fmt.Fprintln(&out, display(line))
		var row []posValuePair
		for len(values) > 0 && values[0].Pos < start+len(line) {
			v := &values[0]
			values = values[1:]
			if v.Pos == r.Got {
				got = v
			}
			if v.Pos == r.Want {
				want = v
			}
			if !v.Powered {
				continue
			}
			entry := *v
			entry.Pos = 1 + runewidth.StringWidth(display(line[:v.Pos-start]))
			row = append(row, entry)
		}
		if len(row) > 0 {
			out.WriteString(format(row))
		}
		start += len(line) + 1
	}
	if width > 0 {
		// Leave room for the indentation added by testing.T.
		lines := strings.Split(out.String(), "\n")
		out.Reset()
		for i, s := range lines {
			if runewidth.StringWidth(s) > width-16 && s != "" {
				lines[i] = truncate(s, width-16, "[omitted]...")
			}
		}
		out.WriteString(strings.Join(lines, "\n"))
	}
	if len(messages) > 0 {
		out.WriteString("Assertion messages:\n")
		for _, msg := range messages {
			fmt.Fprintln(&out, "\t- "+msg)
		}
	}
	if got != nil && want != nil {
		got.OriginalExpr, want.OriginalExpr = r.gotExpr, r.wantExpr
		d, _ := diff(*want, *got, color)
		out.WriteString(d)
	}
	return strings.TrimSuffix(out.String(), "\n")
}
