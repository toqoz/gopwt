package assert

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestByteSliceReports(t *testing.T) {
	for _, tc := range []struct {
		in   []byte
		want string
	}{
		{nil, "[]byte(nil)"},
		{[]byte{}, "[]byte{}"},
		{[]byte("hello"), `[]byte("hello")`},
		{[]byte("こんにちは\r\n"), `[]byte("こんにちは\r\n")`},
		{[]byte(`a\nb`), `[]byte("a\\nb")`},
		{[]byte("�"), `[]byte("�")`},
		{[]byte{0x61, 0x1b}, "[]byte{0x61, 0x1b}"},
		{[]byte{0xff, 0xfe}, "[]byte{0xff, 0xfe}"},
	} {
		got := format([]posValuePair{{pos: 1, value: tc.in}})
		if got != "|\n"+tc.want+"\n" {
			t.Errorf("diagram for %x = %q, want %q", tc.in, got, tc.want)
		}
		if got := formatValueForDiff(tc.in); got != tc.want {
			t.Errorf("diff value for %x = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestByteSliceDiff(t *testing.T) {
	var r Recorder
	r.Start("bytes.Equal(b, want)", "").Compare(12, "b", 15, "want")
	r.record(12, []byte("blue"))
	r.record(15, []byte("gold"))
	got := r.render(nil, 0, false)
	for _, part := range []string{`-[]byte("gold")`, `+[]byte("blue")`} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %s in %s", part, got)
		}
	}
}

func TestInvalidUTF8Diff(t *testing.T) {
	for _, tc := range []struct{ want, got string }{
		{"\xfe\x00a", "\xff\x00a"},
		{"\xff", "�"},
		{"\xff", `\xff`},
	} {
		var r Recorder
		r.Start("string(b) == want", "").Compare(0, "string(b)", 13, "want")
		r.record(0, tc.got)
		r.record(7, []byte(tc.got))
		r.record(13, tc.want)
		report := r.render(nil, 0, false)
		if !utf8.ValidString(report) || strings.ContainsRune(report, 0) ||
			!strings.Contains(report, "\n-"+strconv.Quote(tc.want)+"\n+"+strconv.Quote(tc.got)) {
			t.Errorf("unreadable diff for %q vs %q:\n%s", tc.want, tc.got, report)
		}
	}
}
