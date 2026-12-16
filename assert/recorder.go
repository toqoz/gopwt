package assert

import (
	"fmt"
	"os"
	"reflect"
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

type comparison struct {
	got, want         int
	gotExpr, wantExpr string
	whenFalse         []int
}

// Recorder belongs to one evaluation of an assertion. Offsets count bytes in
// the original call. Each logical branch can have its own comparison.
type Recorder struct {
	location, source string
	comparison
	branches []comparison
	values   []posValuePair
}

// Start resets the local Recorder for a single evaluation. Generated code
// evaluates this receiver before it evaluates any of the original arguments.
// An optional function value keeps local aliases used even if the only
// reference was the call we replaced, including in a statement header.
func (r *Recorder) Start(source, location string, _ ...func(*testing.T, bool, ...string)) *Recorder {
	*r = Recorder{source: source, location: location, comparison: comparison{got: -1, want: -1}}
	return r
}

// Compare describes an equality and the results that must all be false
// for its diff to explain the failure.
func (r *Recorder) Compare(got int, gotExpr string, want int, wantExpr string, whenFalse ...int) *Recorder {
	c := comparison{got: got, gotExpr: gotExpr, want: want, wantExpr: wantExpr, whenFalse: whenFalse}
	if len(whenFalse) == 0 {
		r.comparison = c
	} else {
		r.branches = append(r.branches, c)
	}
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

// A synchronous recorder is reused across assertions. Waiting until the
// next Start would keep the previous operands reachable across a GC.
func (r *Recorder) release() {
	r.values, r.branches = nil, nil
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
	r.release()
}

// Require preserves assert.Require's error followed by Skip.
func (r *Recorder) Require(t *testing.T, ok bool, messages ...string) {
	if ok {
		r.release()
		return
	}
	t.Helper()
	r.OK(t, false, messages...)
	t.Skip("skip by gopwt/assert.Require")
}

func (r *Recorder) report(messages []string) string {
	width, _, _ := term.GetSize(int(os.Stdout.Fd()))
	return r.render(messages, width, width > 0 && os.Getenv("NO_COLOR") == "")
}

func (r *Recorder) render(messages []string, width int, color bool) string {
	describeErrors(r.values)
	sort.Slice(r.values, func(i, j int) bool { return r.values[i].pos < r.values[j].pos })
	// Only summarize an operand if its diff actually made it into this
	// report. A comparison can be skipped or rescued by another branch.
	var diffs strings.Builder
	compared := make(map[int]bool)
	if r.got >= 0 {
		r.writeDiff(&diffs, r.comparison, color, compared)
	}
	for _, branch := range r.branches {
		r.writeDiff(&diffs, branch, color, compared)
	}

	var out strings.Builder
	values := r.values
	start := 0
	display := func(s string) string { return strings.ReplaceAll(s, "\t", "    ") }
	for _, line := range strings.Split(r.source, "\n") {
		fmt.Fprintln(&out, display(line))
		var row []posValuePair
		for len(values) > 0 && values[0].pos < start+len(line) {
			v := &values[0]
			values = values[1:]
			if v.hidden {
				continue
			}
			entry := *v
			entry.value = diagramPreview(v.value, compared[v.pos])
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
	out.WriteString(diffs.String())
	return strings.TrimSuffix(out.String(), "\n")
}

// Rendering has already sorted the observations by source offset.
func (r *Recorder) at(pos int) *posValuePair {
	i := sort.Search(len(r.values), func(i int) bool { return r.values[i].pos >= pos })
	if i == len(r.values) || r.values[i].pos != pos {
		return nil
	}
	return &r.values[i]
}

func (r *Recorder) writeDiff(out *strings.Builder, c comparison, color bool, compared map[int]bool) {
	for _, pos := range c.whenFalse {
		v := r.at(pos)
		if v == nil {
			return // skipped or unavailable
		}
		if k, ok := v.value.(constantValue); ok {
			if k.repr != "false" {
				return
			}
		} else if b := reflect.ValueOf(v.value); b.Kind() != reflect.Bool || b.Bool() {
			return
		}
	}
	got, want := r.at(c.got), r.at(c.want)
	if got != nil && want != nil {
		if errorAndNil(got.value, want.value) || errorAndNil(want.value, got.value) {
			return
		}
		d := diff(want.value, c.wantExpr, got.value, c.gotExpr, color)
		out.WriteString(d)
		if !strings.HasSuffix(d, "\n") {
			out.WriteByte('\n')
		}
		compared[c.got], compared[c.want] = true, true
	}
}
