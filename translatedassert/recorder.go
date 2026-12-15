package translatedassert

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

// Recorder belongs to one evaluation of an assertion. Offsets count bytes in
// the original call, not hits. Short-circuited operands leave no record.
type Recorder struct {
	Source    string
	Got, Want int
	values    []posValuePair
}

// Record saves a value without formatting it on the success path.
func (r *Recorder) Record(offset int, value any) {
	r.values = append(r.values, NewPosValuePair(offset, value, true, ""))
}

// OK reports a failed instrumented assertion.
func (r *Recorder) OK(t *testing.T, ok bool, messages ...string) {
	if !ok {
		t.Helper()
		t.Error("[FAIL Assertion]\n" + r.report(messages))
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
			entry := *v
			entry.Pos = 1 + runewidth.StringWidth(display(line[:v.Pos-start]))
			row = append(row, entry)
		}
		if len(row) > 0 {
			out.WriteString(format(row))
		}
		start += len(line) + 1
	}
	for _, msg := range messages {
		fmt.Fprintln(&out, msg)
	}
	if got != nil && want != nil {
		got.OriginalExpr, want.OriginalExpr = "got", "want"
		d, _ := diff(*want, *got)
		out.WriteString(d)
	}
	return strings.TrimSuffix(out.String(), "\n")
}
