package main

import (
	"slices"
	"strings"
	"testing"
)

// Match each failure separately. A diff for one disjunct must not satisfy
// a check for another one, even when the two expressions share a label.
func testCommonReports(t *testing.T, out string) {
	t.Helper()
	reports := make(map[string]string)
	for _, report := range strings.Split(out, "[FAIL Assertion]\n")[1:] {
		line, body, _ := strings.Cut(report, "\n")
		expr := strings.TrimSpace(line)
		if _, ok := reports[expr]; !ok {
			reports[expr] = body
		}
	}
	for _, tc := range []struct {
		call  string
		wants []string
	}{
		{"a.OK(t, ready && got == want)", []string{"[int] want"}},
		{"a.OK(t, ready && got == 17)", []string{"[int] 17"}},
		{"a.OK(t, ready && 12 == 15)", []string{"[int] 15"}},
		{"a.OK(t, ready && (12 == 15 || 3 == 7))", []string{"[int] 15", "[int] 7"}},
		{"a.OK(t, !ready && (12 == 15 || 3 == 7))", nil},
		{"a.OK(t, ready && &got == nil)", []string{"[<nil>] nil"}},
		{"a.OK(t, ready && seq.Equal(left, right))", []string{"[[]int] right"}},
		{"a.OK(t, seq.Equal[[]int, int](left, right))", []string{"[[]int] right"}},
		{"a.OK(t, bytes.Equal([]byte{3}, []byte{5}))", []string{"[[]uint8] []byte{5}"}},
		{"a.OK(t, maps.Equal(map[int]int{0: 3}, map[int]int{0: 5}))", []string{"[map[int]int] map[int]int{0: 5}"}},
		{"a.OK(t, got == want && got == 17)", []string{"[int] want"}},
		{"a.OK(t, got == want || got == 17)", []string{"[int] want", "[int] 17"}},
		{"a.OK(t, s == other || seq.Equal(left, right) || got == want)", []string{"[string] other", "[[]int] right", "[int] want"}},
		{"a.OK(t, (got == want || ready) && got == 17)", []string{"[int] 17"}},
		{"a.OK(t, got == got && !ready)", nil},
		{"a.OK(t, !ready && got == want)", nil},
		{"a.OK(t, !ready && seq.Equal(left, right))", nil},
		{"a.OK(t, !ready && skipped() == 17)", nil},
		{"a.OK(t, pretend{}.Equal(got, want))", nil},
		{"a.OK(t, !(got == got))", nil},
		{"a.OK(t, ok)", nil},
		{"assert.OK(t, ready && got == next())", []string{"[int] next()"}},
		{"assert.OK(t, !ready || got == next())", []string{"[int] next()"}},
		{"assert.OK(t, got == next() && ready)", []string{"[int] next()"}},
		{"assert.OK(t, (got == next() || ready) && got == 7)", []string{"[int] 7"}},
		{"assert.OK(t, ready && (got == next() || got == 7))", []string{"[int] next()", "[int] 7"}},
		{"assert.OK(t, !ready && got == next())", nil},
		{"assert.OK(t, ready && got < next())", nil},
		{"assert.OK(t, ready && got ==", []string{"[int] next()"}},
		{"check(t, got == want)", []string{"[int] want"}},
		{"again(t, got == want)", []string{"[int] want"}},
		{"check(t, a.Equal(got, want))", nil},
		{"must(t, got == want)", []string{"[int] want"}},
	} {
		body, ok := reports[tc.call]
		var wants []string
		for line := range strings.SplitSeq(body, "\n") {
			if label, yes := strings.CutPrefix(strings.TrimSpace(line), "--- ["); yes {
				wants = append(wants, "["+label)
			}
		}
		if !ok || !slices.Equal(wants, tc.wants) {
			t.Errorf("%s: expected diffs %q, found %q (report present: %t)", tc.call, tc.wants, wants, ok)
		}
	}
	for _, tc := range []struct {
		call    string
		markers int
		change  string
	}{
		{"a.OK(t, n+next() == want)", 5, "-9\n        +5"},
		{`a.OK(t, (n+next())*2 == want, fmt.Sprint("nested"))`, 6, "-9\n        +10"},
		{"a.OK(t, want == n-next())", 5, "-1\n        +9"},
		{"a.OK(t, mask+inc() == count(7))", 5, "-7\n        +5"},
		{"a.OK(t, (n+next())&7 == want)", 6, "-9\n        +5"},
		{"a.OK(t, (n+next())/2 == want)", 6, "-9\n        +2"},
		{"a.OK(t, x+y == update())", 5, "-4\n        +5"},
		{"a.OK(t, x+y == boxed())", 3, "-4\n        +5"},
		{"assert.OK(t, ready && got == next())", 5, "-2\n        +3"},
		{"assert.OK(t, !ready && got == next())", 3, "false"},
		{"assert.OK(t, ready && got < next())", 5, "false"},
		{"assert.OK(t, ready && got+next() == 7)", 6, "-7\n        +5"},
		{`assert.OK(t, ready && got == next(), fmt.Sprint("extra"))`, 5, "-2\n        +3"},
		{`assert.OK(t, ready && got == next(), func() string { got = 99; return "changed" }())`, 5, "-2\n        +3"},
	} {
		body := reports[tc.call]
		marks, _, _ := strings.Cut(body, "\n")
		if strings.Count(marks, "|") != tc.markers || !strings.Contains(body, tc.change) {
			t.Errorf("%s: missing intermediate or wrong diff\n%s", tc.call, body)
		}
	}
}
