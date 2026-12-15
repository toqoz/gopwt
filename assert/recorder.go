package assert

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

type posValuePair struct {
	pos    int
	value  any
	hidden bool
}

// Recorder belongs to one evaluation of an assertion. Offsets count bytes in
// the original call, not hits. Short-circuited operands leave no record.
type Recorder struct {
	location          string
	source            string
	got, want         int
	gotExpr, wantExpr string
	values            []posValuePair
}

// Start resets the local Recorder for a single evaluation. Generated code
// evaluates this receiver before it evaluates any of the original arguments.
func (r *Recorder) Start(source, location string) *Recorder {
	*r = Recorder{source: source, location: location, got: -1, want: -1}
	return r
}

// Compare identifies the operands of == or reflect.DeepEqual.
func (r *Recorder) Compare(got int, gotExpr string, want int, wantExpr string) *Recorder {
	r.got, r.gotExpr = got, gotExpr
	r.want, r.wantExpr = want, wantExpr
	return r
}

type constantValue struct{ typ, repr string }

func (c constantValue) GoString() string { return c.repr }

// Constant records the compiler's representation without converting the operand.
func (r *Recorder) Constant(offset int, typ, repr string) *Recorder {
	r.record(offset, constantValue{typ, repr})
	return r
}

// Literal keeps a literal for comparison without repeating it in the diagram.
func (r *Recorder) Literal(offset int, typ, repr string) *Recorder {
	r.record(offset, constantValue{typ, repr})
	r.values[len(r.values)-1].hidden = true
	return r
}

// Keep the slice growth path out of every generated capture. Inlining
// it at thousands of call sites can dominate compile time and binary size.
//
//go:noinline
func (r *Recorder) record(offset int, value any) {
	r.values = append(r.values, posValuePair{pos: offset, value: value})
}

// OK reports a failed instrumented assertion.
func (r *Recorder) OK(t *testing.T, ok bool, messages ...string) {
	if !ok {
		t.Helper()
		header := "[FAIL Assertion]"
		if r.location != "" {
			header += " " + r.location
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
	sort.Slice(r.values, func(i, j int) bool { return r.values[i].pos < r.values[j].pos })
	var out strings.Builder
	var got, want *posValuePair
	values := r.values
	start := 0
	display := func(s string) string { return strings.ReplaceAll(s, "\t", "    ") }
	for _, line := range strings.Split(r.source, "\n") {
		fmt.Fprintln(&out, display(line))
		var row []posValuePair
		for len(values) > 0 && values[0].pos < start+len(line) {
			v := &values[0]
			values = values[1:]
			if v.pos == r.got {
				got = v
			}
			if v.pos == r.want {
				want = v
			}
			if v.hidden {
				continue
			}
			entry := *v
			entry.pos = 1 + runewidth.StringWidth(display(line[:v.pos-start]))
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
			fmt.Fprintln(&out, "    - "+msg)
		}
	}
	if got != nil && want != nil {
		d := diff(want.value, r.wantExpr, got.value, r.gotExpr, color)
		out.WriteString(d)
	}
	return strings.TrimSuffix(out.String(), "\n")
}
