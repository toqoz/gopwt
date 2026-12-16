package assert

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWhitespaceInWholeLineChanges(t *testing.T) {
	for _, tc := range []struct{ name, want, got, part string }{
		{"indent", "\t\tfmt.Println(\"hello\")", "\t\tlog.Fatal(err)", "-\t\tfmt.Println(\"hello\")\n+\t\tlog.Fatal(err)\n"},
		{"wide space", "山田　太郎", "鈴木　次郎", "-山田　太郎\n+鈴木　次郎\n"},
		{"tab to spaces", "\talpha", "    bravo", "-\\talpha\n+    bravo\n"},
		{"different spacing", "old　name", "new text", "-old\\u3000name\n+new text\n"},
		{"several lines", "\tbefore\n\t\txxxx", "\tafter\n\t\tyyyy", "-\tbefore\n-\t\txxxx\n+\tafter\n+\t\tyyyy\n"},
		{"unequal groups", "\talpha\n\tbravo", "\tcharlie\n\tdelta\n\techo", "-\talpha\n-\tbravo\n+\tcharlie\n+\tdelta\n+\techo\n"},
		{"literal tab", "\tinput:\t", "\toutput:\\t", "-\tinput:\\t\n+\toutput:\\\\t\n"},
		{"trailing spaces", "hello", "world   ", "-hello\n+world\\x20\\x20\\x20\n"},
		{"literal trailing escape", "a ", `a\x20`, "-a\\x20\n+a\\\\x20\n"},
		{"controls", "\tbefore\x1b", "\tafter\x00", "-\tbefore\\x1b\n+\tafter\\x00\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, pad := range []string{"", strings.Repeat("unchanged\n", 10)} {
				out := diff(pad+tc.want, "want", pad+tc.got, "got", false)
				if !strings.Contains(out, tc.part) {
					t.Errorf("want %q in\n%s", tc.part, out)
				}
			}
		})
	}
}

func TestEmptySliceWhitespace(t *testing.T) {
	for _, tc := range []struct{ input, part string }{
		{"山田　太郎 様", `[]byte("山田　太郎 様")`},
		{"山田　太郎 様\n山田　花子 様\n", "山田　太郎 様\n山田　花子 様"},
		{"{\n\t\"name\": \"山田　太郎\"\n}", "{\n\t\"name\": \"山田　太郎\"\n}"},
		{"👨‍👩‍👧\nfamily", "👨‍👩‍👧\nfamily"},
		{"  \ntext ", `\x20\x20` + "\n" + `text\x20`},
		{"\t\n　\n", "\\t\n\\u3000"},
		{"123\tABC\t\n456\tDEF\t\n", "123\tABC\\t\n456\tDEF\\t"},
		{"\tcontrol\x1b\n\tx\x00\r\n\ttext\xff", "\tcontrol\\x1b\n\tx\\x00\\r\n\ttext\\xff"},
	} {
		for _, empty := range [][]byte{nil, {}} {
			text := []byte(tc.input)
			minus := diff(text, "text", empty, "empty", false)
			plus := diff(empty, "empty", text, "text", false)
			if !strings.Contains(minus, "\n-"+strings.ReplaceAll(tc.part, "\n", "\n-")+"\n") ||
				!strings.Contains(plus, "\n+"+strings.ReplaceAll(tc.part, "\n", "\n+")+"\n") {
				t.Errorf("whitespace for %q:\n%s%s", tc.input, minus, plus)
			}
		}
	}
}

func TestWhitespaceOnAddedAndRemovedLines(t *testing.T) {
	a := "start\nend"
	b := "start\n\t山田　太郎\n\t\none\t\nend"
	for _, pad := range []string{"", strings.Repeat("keep\n", 10)} {
		add := diff(pad+a, "a", pad+b, "b", false)
		remove := diff(pad+b, "b", pad+a, "a", false)
		if !strings.Contains(add, "+\t山田　太郎\n+\\t\n+one\\t\n") || !strings.Contains(remove, "-\t山田　太郎\n-\\t\n-one\\t\n") {
			t.Errorf("added or deleted lines lost whitespace:\n%s%s", add, remove)
		}
	}
}

func TestWhitespaceInColoredLines(t *testing.T) {
	want, got := "\talpha\n\tbravo\n", "\tcharlie\n\tdelta\n"
	for _, pad := range []string{"", strings.Repeat("row\n", 10)} {
		report := diff(pad+want, "a", pad+got, "b", true)
		if !strings.Contains(report, "\x1b[31m-\talpha\x1b[39m\n") || !strings.Contains(report, "\x1b[32m+\tdelta\x1b[39m\n") {
			t.Error(report)
		}
	}
}

// Formatting can change the width but must never move text across a line
// boundary. Include malformed bytes and literal escapes on the same line.
func FuzzLineWhitespace(f *testing.F) {
	f.Add("\told\n\tfoo\t\n", "\tnew\n\tbar\n\tbaz\n")
	f.Add("\tname　A\r\nend", "\tname\tB\n")
	f.Add("\x00\t\xff\n\n\tbytes", "\x1b\t\\xff\n\ttext")
	f.Fuzz(func(t *testing.T, a, b string) {
		lines := lineEdits(a, b)
		raw := slices.Clone(lines)
		displayEdits(lines, true)
		for i, d := range lines {
			s := d.Text
			if d.Type != raw[i].Type || strings.HasSuffix(s, "\n") != strings.HasSuffix(raw[i].Text, "\n") || strings.Contains(strings.TrimSuffix(s, "\n"), "\n") ||
				!utf8.ValidString(s) || strings.ContainsAny(s, "\x00\r\x1b") {
				t.Fatalf("line %d changed shape: %q -> %q", i, raw[i].Text, s)
			}
		}
	})
}
