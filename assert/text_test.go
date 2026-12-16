package assert

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

func TestDiffKeepsReadableContext(t *testing.T) {
	for _, tc := range []struct{ want, got, part string }{
		{"{\n\t\"name\": \"alice\"\n}", "{\n\t\"name\": \"alica\"\n}", "\t" + `"name": "alic[-e-]{+a+}"`},
		{"a\tC:\\Users\\alice", "a\tC:\\Users\\alica", "a\t" + `C:\Users\alic[-e-]{+a+}`},
		{"山田　次郎　様", "山田　太郎　様", "山田　[-次-]{+太+}郎　様"},
		{"key:\tvalue", "key: value", `key:[-\t-]{+ +}value`},
		{"first　last", "first last", `first[-\u3000-]{+ +}last`},
		{"a line\r\nend", "a line\nend", `a line[-\r-]`},
		{"before\nid: 4021\nafter", "before\nid: 402\xb1\nafter", `id: 402[-1-]{+\xb1+}`},
		{"before\nname: example\nafter", "before\nname: \xe5xample\nafter", `name: [-e-]{+\xe5+}xample`},
		{"key: 1234\x1b[0m", "key: 1235\x1b[0m", `123[-4-]{+5+}\x1b[0m`},
	} {
		for _, p := range [][2]any{{tc.want, tc.got}, {[]byte(tc.want), []byte(tc.got)}} {
			out := diff(p[0], "a", p[1], "b", false)
			if !strings.Contains(out, tc.part) || !utf8.ValidString(out) || strings.ContainsAny(out, "\r\x1b") {
				t.Errorf("%T: want %q in\n%s", p[0], tc.part, out)
			}
		}
	}
}

func TestLiteralEscapesAreDistinct(t *testing.T) {
	for _, tc := range []struct{ raw, literal string }{
		{"\xff", `\xff`}, {"\x00", `\x00`}, {"\t", `\t`}, {"\u3000", `\u3000`},
	} {
		a, b := "prefix\nvalue: "+tc.raw+"\nend", "prefix\nvalue: "+tc.literal+"\nend"
		out := diff(a, "a", b, "b", false)
		inline := "[-" + tc.literal + "-]{+\\" + tc.literal + "+}"
		lines := "-value: " + tc.literal + "\n+value: \\" + tc.literal
		if !strings.Contains(out, inline) && !strings.Contains(out, lines) {
			t.Errorf("ambiguous escape in %q", out)
		}
	}
}

func TestBinaryThreshold(t *testing.T) {
	for _, tc := range []struct {
		data string
		hex  bool
	}{
		{"\x124Vx", true}, {"RT\x00\x124W", true}, {"\xffabc", true},
		{"\xffabcd", false}, {"hello\x00", false}, {"hello\x1b", false},
		{"\t\r\n", false}, {"世界　", false}, {"�", false},
	} {
		b, _ := asBytes([]byte(tc.data))
		if b.binary() != tc.hex {
			t.Errorf("binary(%q) should be %t", tc.data, tc.hex)
		}
	}
}

// Restoring either side of the edit script must preserve every original
// byte, even when the input contains would-be markers or a real U+FFFD.
func FuzzTextDiff(f *testing.F) {
	f.Add("id: 4021", "id: 402\xb1")
	f.Add("abc\uE000\uE001\xfe\ufffd", "abc\xff\uE000\uE001\ufffd")
	f.Add("a\n\x00\xff", "a\n\\x00\\xff")
	f.Add("\xff\xfe\uFFFD", "\xfe\xff\uFFFD")
	f.Fuzz(func(t *testing.T, a, b string) {
		var oldText, newText strings.Builder
		edits := charaDiff(a, b)
		for _, d := range edits {
			if d.Type != diffmatchpatch.DiffInsert {
				oldText.WriteString(d.Text)
			}
			if d.Type != diffmatchpatch.DiffDelete {
				newText.WriteString(d.Text)
			}
		}
		if oldText.String() != a || newText.String() != b {
			t.Fatalf("byte mismatch for %q and %q: %#v", a, b, edits)
		}
		displayEdits(edits, false)
		for _, d := range edits {
			if !utf8.ValidString(d.Text) || strings.ContainsAny(d.Text, "\x00\x1b\r") {
				t.Fatalf("invalid report text %q", d.Text)
			}
		}
	})
}

func TestConsecutiveLiteralEscapes(t *testing.T) {
	for _, prefix := range []string{"", strings.Repeat("row\n", 15)} {
		bad := prefix + "a:\xff\nb:\xfe"
		literal := prefix + `a:\xff` + "\n" + `b:\xfe`
		for _, values := range [][2]string{{bad, literal}, {literal, bad}} {
			report := diff(values[0], "want", values[1], "got", false)
			for _, escape := range []string{`\xff`, `\xfe`} {
				if strings.Count(report, escape) != 2 || strings.Count(report, `\`+escape) != 1 {
					t.Errorf("ambiguous %s in\n%s", escape, report)
				}
			}
		}
	}
}
