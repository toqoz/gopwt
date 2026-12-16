package assert

import (
	"encoding/json"
	"fmt"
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

func TestBytePair(t *testing.T) {
	for _, tc := range []struct{ suffix, rendered string }{
		{"\x00", `\x00`}, {"\x1b", `\x1b`}, {"\ufeff", `\ufeff`}, {"\u3000", `\u3000`},
	} {
		got := diff([]byte("hello"), "want", []byte("hello"+tc.suffix), "got", false)
		if strings.Contains(got, "0x") || !strings.Contains(got, "[[]byte] want") || !strings.Contains(got, tc.rendered) {
			t.Errorf("inconsistent byte display:\n%s", got)
		}
	}
	got := diff([]byte("hello"), "want", []byte{0, 0, 0, 1}, "got", false)
	if !strings.Contains(got, "0x68") || !strings.Contains(got, "0x0") {
		t.Errorf("mixed text and binary:\n%s", got)
	}
}

func TestNamedBytes(t *testing.T) {
	b := json.RawMessage(`"こんにちは　世界"`)
	typ := fmt.Sprintf("%T", b)
	got := diff(b, "want", json.RawMessage(`null`), "got", false)
	if !strings.Contains(got, "["+typ+"] want") || !strings.Contains(got, typ+`("\"こんにちは\u3000世界\"")`) {
		t.Error(got)
	}
	if !strings.Contains(format([]posValuePair{{pos: 1, value: b}}), `こんにちは\u3000世界`) {
		t.Error("lost readable text")
	}
}

func TestInvalidByteKeepsLines(t *testing.T) {
	prefix := strings.Repeat("unchanged\n", 119)
	suffix := strings.Repeat("unchanged\n", 80)
	a, b := prefix+"row 120: 目\n"+suffix, prefix+"row 120: \xff\n"+suffix
	for _, pair := range [][2]any{{a, b}, {[]byte(a), []byte(b)}} {
		got := diff(pair[0], "want", pair[1], "got", false)
		if !strings.Contains(got, `row 120: [-目-]{+\xff+}`) || strings.Contains(got, `unchanged\nunchanged`) || !utf8.ValidString(got) {
			t.Errorf("lost change in %T: %.180s", pair[0], got)
		}
	}
}

type maskedBytes []byte

func (maskedBytes) GoString() string { return "masked" }

func TestByteFormatter(t *testing.T) {
	s := maskedBytes("secret")
	if got := format([]posValuePair{{pos: 1, value: s}}) + diff(s, "a", maskedBytes("other"), "b", false); strings.Contains(got, "secret") || strings.Contains(got, "0x73") {
		t.Error(got)
	}
}

func TestEscapedNewlineInDiagram(t *testing.T) {
	for _, v := range []any{`a\nb`, constantValue{"string", `"a\\nb"`}} {
		if got := format([]posValuePair{{pos: 1, value: v}}); got != "|\n"+`"a\\nb"`+"\n" {
			t.Errorf("split a literal escape: %q", got)
		}
	}
}
