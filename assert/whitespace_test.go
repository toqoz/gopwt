package assert

import (
	"fmt"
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
		{"unequal trailing tabs", "alpha\t\t", "bravo\t", "-alpha\\t\\t\n+bravo\\t\n"},
		{"trailing tabs", "alpha\t\n\t", "bravo\t\n\t\t", "-alpha\\t\n-\\t\n+bravo\\t\n+\\t\\t\n"},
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
		{"\t\nanchor\n\\t", "\\t\nanchor\n\\\\t"},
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
	f.Add("\t\nanchor\n", "anchor\n\\t")
	f.Fuzz(func(t *testing.T, a, b string) {
		lines := lineEdits(a, b)
		raw := slices.Clone(lines)
		displayEdits(lines, true)
		seen := make(map[string]string)
		for i, d := range lines {
			s := d.Text
			key := strings.TrimSuffix(s, "\n")
			source := strings.TrimSuffix(raw[i].Text, "\n")
			if prev, ok := seen[key]; ok && prev != source {
				t.Fatalf("%q and %q both rendered as %q", prev, source, key)
			}
			seen[key] = source
			if d.Type != raw[i].Type || strings.HasSuffix(s, "\n") != strings.HasSuffix(raw[i].Text, "\n") || strings.Contains(strings.TrimSuffix(s, "\n"), "\n") ||
				!utf8.ValidString(s) || strings.ContainsAny(s, "\x00\r\x1b") {
				t.Fatalf("line %d changed shape: %q -> %q", i, raw[i].Text, s)
			}
		}
	})
}

func TestBlockIndentation(t *testing.T) {
	old := "func product() {\n\tswitch x {\n\tcase 1:\n\t\treturn true\n\t}\n}"
	newText := "func require() {\n\tif !ok {\n\t\tt.Helper()\n\t\tt.Fatal()\n\t}\n}"
	for _, pad := range []string{"", strings.Repeat("fixed\n", 10)} {
		got := diff(pad+old, "a", pad+newText, "b", false)
		if strings.Contains(got, `\t`) || !strings.Contains(got, "-\t\treturn true") || !strings.Contains(got, "+\t\tt.Helper()") {
			t.Error(got)
		}
	}
}

func TestIndentationAndBodyAreSeparate(t *testing.T) {
	for _, tc := range []struct{ a, b, part string }{
		{"\t\talpha", "    bravo\tfield", `-\t\talpha`},
		{"\told\tvalue", "\tnew other", "\n-\told\\tvalue\n"},
		{"\t\talpha", "\tbravo", "\n-\t\talpha\n+\tbravo\n"},
		{"\t\talpha", "\t　bravo", "\n-\t\talpha\n+\t\\u3000bravo\n"},
	} {
		if got := diff(tc.a, "a", tc.b, "b", false); !strings.Contains(got, tc.part) {
			t.Errorf("want %q in %s", tc.part, got)
		}
	}
}

func TestEscapeCollisionsAcrossLines(t *testing.T) {
	for _, pad := range []string{"same\n", strings.Repeat("same\n", 20)} {
		for _, tc := range []struct{ raw, literal string }{
			{"\t", `\t`}, {" ", `\x20`}, {"\x00", `\x00`}, {"\xff", `\xff`}, {"　", `\u3000`},
		} {
			a, b := tc.raw+"\n"+pad, pad+tc.literal
			got := diff(a, "a", b, "b", false)
			if !strings.Contains(got, "\n-"+tc.literal+"\n") || !strings.Contains(got, "\n+\\"+tc.literal+"\n") {
				t.Errorf("ambiguous line in %q", got)
			}
		}
	}
}

func TestIndentationAtBlockBoundary(t *testing.T) {
	before := "func a() {\n\tshared()\n}"
	after := "func b() {\n\tstart()\n\tshared()\n}"
	for _, pair := range [][2]string{{before, after}, {after, before}} {
		if got := diff(pair[0], "a", pair[1], "b", false); !strings.Contains(got, "\tstart()") {
			t.Error(got)
		}
	}
	// Shared context must not mask an actual change of indentation style.
	got := diff("\tshared()\n\talpha", "a", "\tshared()\n    bravo", "b", false)
	if !strings.Contains(got, `-\talpha`) {
		t.Error(got)
	}
}

func TestEscapeChain(t *testing.T) {
	a := "\tA:\xff\nsame\n\tA:" + `\\xff`
	b := "\tA:" + `\xff` + "\nsame\n\tA:" + `\\\\xff`
	edits := lineEdits(a, b)
	displayEdits(edits, true)
	seen := map[string]bool{}
	for _, e := range edits {
		line := strings.TrimSuffix(e.Text, "\n")
		if line == "same" {
			continue
		}
		if !strings.HasPrefix(line, "\tA:") || seen[line] {
			t.Errorf("ambiguous indentation or escape: %q", line)
		}
		seen[line] = true
	}
}

func TestLargeReplacementKeepsIndentation(t *testing.T) {
	a := strings.Repeat("\talpha\tfield\n", 100)
	b := strings.Repeat("\tbravo\tfield\n", 100)
	got := diff(a, "a", b, "b", false)
	if strings.Count(got, "-\talpha\\tfield\n") != 100 || strings.Count(got, "+\tbravo\\tfield\n") != 100 {
		t.Fatal("expected raw indentation and escaped separators on every line")
	}
}

// Measure the display pass separately from the initial line diff.
func BenchmarkDisplayReplacement(b *testing.B) {
	for _, n := range []int{200, 2000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			lines := lineEdits(strings.Repeat("\talpha\tfield\n", n), strings.Repeat("\tbravo\tvalue\n", n))
			b.ReportAllocs()
			for b.Loop() {
				displayEdits(slices.Clone(lines), true)
			}
		})
	}
}
