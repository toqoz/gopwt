package assert

import (
	"fmt"
	"strings"
	"testing"
)

func TestEmptyByteDiff(t *testing.T) {
	type payload []byte
	for _, tc := range []struct {
		want, got     any
		before, after string
	}{
		{[]byte("hello world"), []byte{}, `[]byte("hello world")`, "[]byte{}"},
		{[]byte("hello world"), []byte(nil), `[]byte("hello world")`, "[]byte(nil)"},
		{[]byte("[]byte{}\n"), []byte{}, `[]byte("[]byte{}\n")`, "[]byte{}"},
		{[]byte("a\n\nb\n"), []byte(nil), "a\n\nb", "[]byte(nil)"},
		{[]byte(nil), []byte{}, "[]byte(nil)", "[]byte{}"},
		{[]byte{0, 1}, []byte{}, "[]byte{0x0, 0x1}", "[]byte{}"},
		{payload("[]byte{}"), []byte{}, `assert.payload("[]byte{}")`, "[]byte{}"},
		{[]byte("[]byte(nil)"), []byte(nil), `[]byte("[]byte(nil)")`, "[]byte(nil)"},
	} {
		for _, reverse := range []bool{false, true} {
			a, b, before, after := tc.want, tc.got, tc.before, tc.after
			if reverse {
				a, b, before, after = b, a, after, before
			}
			got := diff(a, "want", b, "got", false)
			before = strings.ReplaceAll(before, "\n", "\n-")
			after = strings.ReplaceAll(after, "\n", "\n+")
			if !strings.HasSuffix(got, "-"+before+"\n+"+after+"\n") {
				t.Error(got)
			}
		}
	}
}

func TestEmptyByteMultilineReport(t *testing.T) {
	var rows strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&rows, "row %02d: %s\n", i, strings.Repeat("x", 21))
	}
	for _, empty := range [][]byte{nil, {}} {
		var r Recorder
		r.Start("bytes.Equal(got, want)", "").Compare(12, "got", 17, "want")
		r.record(12, empty)
		r.record(17, []byte(rows.String()))
		out := r.render(nil, 0, false)
		_, body, ok := strings.Cut(out, "--- ")
		if !ok || strings.Contains(body, "0x") || strings.Count(body, "\n-row ") != 60 ||
			!strings.Contains(body, "@@ -1,60 +1,1 @@\n") || !strings.HasSuffix(body, fmt.Sprintf("\n+%#v", empty)) {
			t.Errorf("lost complete rows when comparing against %#v: %.180s", empty, body)
		}
	}
}

func TestUnchangedJoiner(t *testing.T) {
	const family = "👨‍👩‍👧"
	for _, prefix := range []string{"", strings.Repeat("row\n", 15)} {
		got := diff(prefix+family+" count: 1", "want", prefix+family+" count: 2", "got", false)
		if !strings.Contains(got, family+" count: [-1-]{+2+}") {
			t.Error(got)
		}
	}
	got := diff("prefix 👨‍👩 suffix", "want", "prefix 👨👩 suffix", "got", false)
	if !strings.Contains(got, `[-\u200d-]`) {
		t.Error(got)
	}
}

func TestColoredEmptyByteDiff(t *testing.T) {
	got := diff([]byte{}, "want", []byte("one\ntwo\n"), "got", true)
	want := "@@ -1,1 +1,2 @@\n\x1b[31m-[]byte{}\x1b[39m\n\x1b[32m+one\x1b[39m\n\x1b[32m+two\x1b[39m\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("missing line boundaries in %q", got)
	}
}
