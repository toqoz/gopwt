package assert

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

func TestWhitespaceInWholeLineChanges(t *testing.T) {
	for _, tc := range []struct{ name, want, got, part string }{
		{"indent", "\t\tfmt.Println(\"hello\")", "\t\tlog.Fatal(err)", "-\t\tfmt.Println(\"hello\")\n+\t\tlog.Fatal(err)\n"},
		{"no other spacing", "山田　太郎", "鈴木次郎", "-山田　太郎\n+鈴木次郎\n"},
		{"new indent", "var x = 1", "var (\n\tx = 1\n)", "+var (\n+\tx = 1\n+)"},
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
	f.Add("a\tb\tc\na\tb\tc", "a  b\tc\na\u00a0b\tc")
	f.Add("a b\nx\u200dy", "a  b\nxy")
	f.Add("x\ty\np\nx\\ty", "x y\nq\nx\\\\ty")
	f.Add(" \n", "\\x\u200d20")
	f.Add("\\\t", "\\\u200d\\t\n")
	const common = `\\\u200dt` + "\n"
	f.Add(common+"\t", common+"\\\u200dt")
	f.Add("x\t\\t\nx\t\t\\t", "x \\\\t\nx\t\\t")
	f.Add(" \nanchor\n"+`literal: \u200d`, "\\x\u200d20\nanchor\n"+`literal: \u200d`)
	f.Add(" \nanchor\n\\\\u\u200d200d", "\\x\u200d20\nanchor\n\\u200d")
	f.Add("\tfoo\tbar\tz", "\t\tfoo    bar\tz")
	f.Add("\t\u200dfoo", "\t\tfoo")
	f.Add("\t}\n    }", "\t\t}")
	f.Add("\tC:\\src", "\t\tC:\\src")
	// Escaping the first indent creates a second collision across blocks.
	f.Add("\t\tab\ny\n  x\n", "y\n\t\ta\u200db\n    ab\n")
	f.Fuzz(func(t *testing.T, a, b string) {
		lines := lineEdits(a, b)
		raw := slices.Clone(lines)
		displayEdits(lines, true)
		seen := make(map[string]string)
		type sources struct {
			first    string
			multiple bool
		}
		removed, added := map[string]sources{}, map[string]sources{}
		for i, d := range lines {
			s := d.Text
			key := strings.TrimSuffix(s, "\n")
			source := strings.TrimSuffix(raw[i].Text, "\n")
			if prev, ok := seen[key]; ok && prev != source {
				t.Fatalf("%q and %q both rendered as %q", prev, source, key)
			}
			seen[key] = source
			if d.Type != diffmatchpatch.DiffEqual {
				// Check both directions, including duplicate rows on either side.
				mine, other := removed, added
				if d.Type == diffmatchpatch.DiffInsert {
					mine, other = added, removed
				}
				key = foldedLine(key)
				source = depthKey(source)
				if prev, ok := other[key]; ok && (prev.multiple || prev.first != source) {
					t.Fatalf("ambiguous line after folding whitespace: %q in %q vs %q", key, a, b)
				}
				prev, ok := mine[key]
				mine[key] = sources{source, prev.multiple || ok && prev.first != source}
			}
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

// Treat leading indentation as a single space, just like any other run.
func foldedLine(line string) string {
	line = strings.ReplaceAll(line, "\u200d", "")
	return strings.Join(strings.Fields("["+line+"]"), " ")
}

func TestLargeReplacementKeepsIndentation(t *testing.T) {
	a := strings.Repeat("\talpha\tfield\n", 100)
	b := strings.Repeat("\tbravo\tfield\n", 100)
	got := diff(a, "a", b, "b", false)
	if strings.Count(got, "-\talpha\tfield\n") != 100 || strings.Count(got, "+\tbravo\tfield\n") != 100 {
		t.Fatal("expected raw indentation and separators on every line")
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

func TestSharedBodySpacing(t *testing.T) {
	for _, pair := range [][2]string{
		{"8081\titem-887\t347\tpending\n2081\titem-318\t425\tpending\n0456\titem-300\t194\tclosed\n7563\titem-213\t456\topen",
			"6104\titem-854\t230\topen\n1532\titem-531\t863\tclosed\n4238\titem-111\t901\topen\n3198\titem-405\t715\tpending"},
		{strings.Repeat("山田　太郎　様"+strings.Repeat("あ", 30)+"\n", 5),
			strings.Repeat("鈴木　次郎　様"+strings.Repeat("え", 30)+"\n", 5)},
	} {
		out := diff(pair[0], "a", pair[1], "b", false)
		if strings.Contains(out, `\t`) || strings.Contains(out, `\u3000`) {
			t.Error(out)
		}
	}
}

func TestAmbiguousSpacingAcrossHunks(t *testing.T) {
	pad := strings.Repeat("same\n", 20)
	for _, tc := range []struct{ a, b, part string }{
		{"id\tname\tage", "id     name\tage", `id\tname`},
		{"山田　太郎", "山田  太郎", `山田\u3000太郎`},
		{"x\u00a0y", "x y", `x\u00a0y`},
		{"x\u200dy", "xy", `x\u200dy`},
		{"a\tb  c", "a\tb c", "a\tb\\x20\\x20c"},
	} {
		a, b := tc.a+"\n"+tc.a+"\n"+pad, pad+tc.b
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			got := diff(pair[0], "a", pair[1], "b", false)
			if strings.Count(got, tc.part) != 2 || strings.Count(got, "@@ -") != 2 {
				t.Errorf("want %q twice in\n%s", tc.part, got)
			}
		}
	}
}

func TestSpacingEscapeChain(t *testing.T) {
	a := "id\tname\tage\nx\ty\nliteral:\\t\n"
	b := "id     name\tage\nz\tq\nid\\tname\tage\nid\\\\tname\tage\n"
	got := diff(a, "a", b, "b", false)
	for _, part := range []string{"-id\\tname\tage\n", "-literal:\\\\t\n", "+id\\\\tname\tage\n", "+id\\\\\\\\tname\tage\n"} {
		if !strings.Contains(got, part) {
			t.Errorf("want %q in\n%s", part, got)
		}
	}
}

func TestJoinerInsideLiteralEscape(t *testing.T) {
	a, b := " \n", "\\x\u200d20"
	lines := lineEdits(a, b)
	displayEdits(lines, true)
	if len(lines) != 2 || foldedLine(strings.TrimSuffix(lines[0].Text, "\n")) == foldedLine(lines[1].Text) {
		t.Fatalf("literal escape still ambiguous: %#v", lines)
	}
}

// Quoting a collision can introduce an escape not used in the first pass.
func TestNewEscapeTokensProtectLiterals(t *testing.T) {
	a := " \nanchor\n" + `literal: \u200d` + "\n"
	b := "\\x\u200d20\nanchor\n" + `literal: \u200d` + "\n"
	edits := lineEdits(a, b)
	displayEdits(edits, true)
	if len(edits) != 4 || edits[3].Text != `literal: \\u200d`+"\n" {
		t.Fatalf("escape introduced during collision resolution was not protected: %#v", edits)
	}
}

// Protecting a new token can itself collide with another spelling.
func TestNewEscapeTokenCollision(t *testing.T) {
	a := " \nanchor\n\\\\u\u200d200d\n"
	b := "\\x\u200d20\nanchor\n\\u200d\n"
	edits := lineEdits(a, b)
	displayEdits(edits, true)
	if len(edits) != 5 ||
		edits[3].Text != `\\\\u\u200d200d`+"\n" ||
		edits[4].Text != `\\u200d`+"\n" {
		t.Fatalf("new escape collision not resolved: %#v", edits)
	}
}

func TestLiteralBackslashesInPaths(t *testing.T) {
	a := "input:\t\npath: C:\\Users\\alice"
	b := "output:\\t\npath: D:\\Users\\bob"
	got := diff(a, "a", b, "b", false)
	for _, part := range []string{`-input:\t`, `+output:\\t`, `-path: C:\Users\alice`, `+path: D:\Users\bob`} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q in\n%s", part, got)
		}
	}
}

// Compare source lines independently of the display pass. Only the count
// of a single repeated indentation character may disappear under folding.
func depthKey(s string) string {
	r, _ := utf8.DecodeRuneInString(s)
	if r != '\t' && !unicode.Is(unicode.Zs, r) {
		return s
	}
	body := strings.TrimLeft(s, string(r))
	next, _ := utf8.DecodeRuneInString(body)
	if next == '\t' || unicode.Is(unicode.Zs, next) || next == '\u200d' {
		return s
	}
	return string(r) + body
}

func TestIndentDepthAndSeparators(t *testing.T) {
	for _, tc := range []struct{ a, b, left, right string }{
		{"\t}", "\t\t}", "\t}", "\t\t}"},
		{"  x", "    x", "  x", "    x"},
		{"　x", "　　x", "　x", "　　x"},
		{"\tx", "    x", "\\tx", "    x"},
		{"\t\tx", "\t x", "\\t\\tx", "\\t\\x20x"},
		{"x", "\tx", "x", "\tx"},
		{"a b", "a  b", "a\\x20b", "a\\x20\\x20b"},
		{"\tfoo\tbar\tz", "\t\tfoo    bar\tz", "\tfoo\\tbar\tz", "\t\tfoo" + strings.Repeat("\\x20", 4) + "bar\tz"},
		{"\t\u200dfoo", "\t\tfoo", "\\t\\u200dfoo", "\\t\\tfoo"},
		{"\tC:\\src", "\t\tC:\\src", "\tC:\\src", "\t\tC:\\src"},
		{"家族: 👨‍👩‍👧 3人", "家族: なし", "家族: 👨‍👩‍👧 3人", "家族: なし"},
		{"👨‍👩", "山田　太郎", "👨‍👩", "山田　太郎"},
	} {
		edits := lineEdits(tc.a, tc.b)
		displayEdits(edits, true)
		if len(edits) != 2 || edits[0].Text != tc.left || edits[1].Text != tc.right {
			t.Errorf("%q vs %q: got %#v, want %q and %q", tc.a, tc.b, edits, tc.left, tc.right)
		}
	}
}

func TestMixedIndentGroup(t *testing.T) {
	edits := lineEdits("\tfoo\n    foo\n\t foo", "\t\tfoo")
	displayEdits(edits, true)
	want := []string{"\\tfoo\n", strings.Repeat("\\x20", 4) + "foo\n", "\\t\\x20foo", "\\t\\tfoo"}
	if len(edits) != len(want) {
		t.Fatal(edits)
	}
	for i, d := range edits {
		if d.Text != want[i] {
			t.Errorf("line %d: got %q, want %q", i, d.Text, want[i])
		}
	}
}

func TestGoIndentationAcrossHunks(t *testing.T) {
	pad := strings.Repeat("same\n", 20)
	out := diff("\t}\n\treturn nil\n"+pad, "a", pad+"\tif ok {\n\t\tsave()\n\t\treturn nil\n\t\t}\n", "b", false)
	for _, part := range []string{"-\t}\n", "-\treturn nil\n", "+\t\treturn nil\n", "+\t\t}\n"} {
		if !strings.Contains(out, part) {
			t.Fatalf("missing %q in %s", part, out)
		}
	}
	if strings.Count(out, "@@ -") != 2 {
		t.Fatal(out)
	}
}

func TestGoFunctionIndentation(t *testing.T) {
	const a = `func splitLines(edits []diffmatchpatch.Diff) []diffmatchpatch.Diff {
	var result []diffmatchpatch.Diff
	for _, edit := range edits {
		for line := range strings.SplitAfterSeq(edit.Text, "\n") {
			if line != "" {
				result = append(result, diffmatchpatch.Diff{Type: edit.Type, Text: line})
			}
		}
	}
	return result
}`
	const b = `func useHunks(a, b string) bool {
	if strings.HasSuffix(a, "\n") != strings.HasSuffix(b, "\n") {
		return true
	}
	if !strings.Contains(a, "\n") && !strings.Contains(b, "\n") {
		return false
	}
	return strings.Count(a, "\n") > 2*contextLines || strings.Count(b, "\n") > 2*contextLines ||
		runewidth.StringWidth(a) > maxTextWidth || runewidth.StringWidth(b) > maxTextWidth
}`
	out := diff(a, "a", b, "b", false)
	if strings.Contains(out, "-\\t") || strings.Contains(out, "+\\t") || !strings.Contains(out, "-\t\t}") || !strings.Contains(out, "+\t}") {
		t.Fatal(out)
	}
}
