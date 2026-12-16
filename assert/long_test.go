package assert

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLongTextReport(t *testing.T) {
	common := strings.Repeat("a", 4096)
	var r Recorder
	r.Start("string(b) == want", "").Compare(0, "string(b)", 13, "want")
	r.record(0, common+"X")
	r.record(7, []byte(common+"X"))
	r.record(10, false)
	r.record(13, common+"Y")
	for _, color := range []bool{false, true} {
		report := r.render(nil, 0, color)
		for _, part := range []string{"string (4097 bytes)", "[]byte", "[-Y-]", "{+X+}", "…aaaa"} {
			if !strings.Contains(report, part) {
				t.Errorf("missing %q", part)
			}
		}
		if len(report) > 500 || strings.Contains(report, strings.Repeat("a", 80)) {
			t.Fatalf("report repeated long values (%d bytes)", len(report))
		}
		if color && !strings.Contains(report, "\x1b[39m") {
			t.Fatal("lost color reset")
		}
	}
}

func TestLongPreviewWithoutDiff(t *testing.T) {
	s := "first" + strings.Repeat("界", 100) + "last"
	for _, v := range []any{s, []byte(s)} {
		var r Recorder
		r.Start("a == b && ok", "").Compare(0, "a", 5, "b", 2)
		r.record(0, v)
		r.record(2, true) // comparison does not explain the failure
		r.record(5, v)
		r.record(10, false)
		got := r.render(nil, 0, false)
		if strings.Contains(got, "@@") || strings.Contains(got, s) ||
			!strings.Contains(got, "first") || !strings.Contains(got, "last") ||
			!strings.Contains(got, "309 bytes") || !utf8.ValidString(got) || strings.ContainsRune(got, '�') {
			t.Fatalf("want a bounded preview on a branch without a diff:\n%s", got)
		}
	}
}

func TestLongLineContext(t *testing.T) {
	same := strings.Repeat("shared line\n", 100)
	before, after := strings.Repeat("A", 400), strings.Repeat("W", 400)
	got := diff(before+"\nB\n"+same+"C\nD", "want", after+"\nX\n"+same+"Y\nZ", "got", false)
	if strings.Count(got, " shared line\n") != 6 || strings.Count(got, "@@ -") != 2 ||
		!strings.Contains(got, "-"+before+"\n-B\n+"+after+"\n+X\n") ||
		!strings.Contains(got, "-C\n-D\n+Y\n+Z\n") {
		t.Fatalf("missing changes or wrong context:\n%s", got)
	}
}

type redacted string

func (redacted) GoString() string { return "<redacted>" }

type opaqueToken string

func (opaqueToken) Format(w fmt.State, verb rune) { fmt.Fprint(w, "<redacted>") }

func TestPreviewRespectsFormatters(t *testing.T) {
	secret := strings.Repeat("sample", 20)
	for _, value := range []any{redacted(secret), opaqueToken(secret)} {
		var r Recorder
		r.Start("valid(token)", "")
		r.record(6, value)
		report := r.render(nil, 0, false)
		if !strings.Contains(report, "<redacted>") || strings.Contains(report, "sample") {
			t.Errorf("diagram bypassed %T's formatter:\n%s", value, report)
		}
	}
}

func TestPreviewPreservesShortValues(t *testing.T) {
	short := strings.Repeat("x", 120)
	if diagramPreview(short, true) != short {
		t.Fatal("changed a short representation")
	}
}

func TestDistantChanges(t *testing.T) {
	text := strings.Repeat("猫", 1000)
	for _, tc := range []struct {
		a, b  string
		parts []string
	}{
		{"left" + text + "one", "west" + text + "two", []string{"[-l-]", "{+w+}", "…", "{+tw"}},
		{text + "X" + text, text + "Y" + text, []string{"[-X-]", "{+Y+}", "…猫", "猫…"}},
		{"old\n" + strings.Repeat("keep\n", 100) + "AAA\n", "new\n" + strings.Repeat("keep\n", 100) + "BBB\n", []string{"old", "new", "@@ -", "AAA", "BBB"}},
	} {
		got := diff(tc.a, "want", tc.b, "got", false)
		if !utf8.ValidString(got) || strings.Contains(got, strings.Repeat("猫", 80)) || strings.Contains(got, strings.Repeat("keep\n", 30)) {
			t.Errorf("unbounded or invalid context (%d bytes)", len(got))
		}
		for _, part := range tc.parts {
			if !strings.Contains(got, part) {
				t.Errorf("missing %q in %.120s", part, got)
			}
		}
	}
}

func TestJapaneseTextWidth(t *testing.T) {
	s := strings.Repeat("漢", 44)
	for _, compared := range []bool{true, false} {
		if diagramPreview(s, compared) != s {
			t.Error("short Japanese text was abbreviated")
		}
	}
	if got := diff(s+"X", "want", s+"Y", "got", false); !strings.Contains(got, s) {
		t.Error(got)
	}
	if got := fmt.Sprintf("%#v", diagramPreview(strings.Repeat("あ", 100), false)); strings.Count(got, "あ") != 48 {
		t.Error(got)
	}
}

func TestBinaryPreview(t *testing.T) {
	got := fmt.Sprintf("%#v", diagramPreview(make([]byte, 4096), false))
	if !strings.HasPrefix(got, "[]byte{0x0") || !strings.Contains(got, "4096 bytes") || len(got) > 120 {
		t.Errorf("%.160s", got)
	}
}

func TestSectionHunk(t *testing.T) {
	var rows strings.Builder
	for _, name := range []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot"} {
		fmt.Fprintf(&rows, "[%s]\nhost = %s\nname = service\npool = 16\ntimeout = 30\nretries = 3\n\n", name, name)
	}
	a := rows.String()
	b := strings.Replace(a, "[delta]\nhost = delta\nname = service\npool = 16\ntimeout = 30", "[delta]\nhost = delta\nname = service\npool = 16\ntimeout = 31", 1)
	got := diff(a, "want", b, "got", false)
	if !strings.Contains(got, "@@ -22,6 +22,6 @@\n [delta]\n") || strings.Contains(got, "[echo]") || !strings.Contains(got, "timeout = 3[-0-]{+1+}") {
		t.Error(got)
	}
}

func TestHunkLineNumbers(t *testing.T) {
	start, middle, end := strings.Repeat("before\n", 10), strings.Repeat("inside\n", 10), strings.Repeat("after\n", 10)
	got := diff(start+middle+"remove\n"+end, "want", start+"add\nextra\n"+middle+end, "got", false)
	for _, part := range []string{"@@ -8,6 +8,8 @@", "+add\n+extra\n", "@@ -18,7 +20,6 @@", "-remove\n"} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q:\n%s", part, got)
		}
	}
}

func TestHunkFinalNewline(t *testing.T) {
	for _, tc := range []struct{ a, b, body string }{
		{"text", "text\n", "-text\n\\ No newline at end of file\n+text\n"},
		{"text\n", "text", "-text\n+text\n\\ No newline at end of file\n"},
		{"", "first\n", "@@ -0,0 +1,1 @@\n+first\n"},
		{"last\n", "", "@@ -1,1 +0,0 @@\n-last\n"},
	} {
		if got := diff(tc.a, "want", tc.b, "got", false); !strings.Contains(got, tc.body) {
			t.Errorf("want %q in %s", tc.body, got)
		}
	}
}

func TestLongColorAndContext(t *testing.T) {
	lines := strings.Repeat("same\n", 12)
	got := diff(lines+"one\n"+lines+"three\n", "want", lines+"two\n"+lines+"four\n", "got", true)
	if strings.Count(got, "@@ -") != 2 || strings.Count(got, "\x1b[39m\n") != 4 {
		t.Errorf("unbalanced color on changed lines %q", got)
	}
}

func TestPreviewCutsBetweenEscapes(t *testing.T) {
	end := strings.Repeat("a", 46)
	s := end + "\x00" + strings.Repeat("middle", 32) + "\u3000" + end
	got := fmt.Sprintf("%#v", diagramPreview(s, false))
	if !strings.HasPrefix(got, `"`+end+"…"+end+`"`) {
		t.Error(got)
	}
}

func TestLongInvalidUTF8(t *testing.T) {
	prefix := strings.Repeat("text", 1024)
	got := diff(prefix+"目", "want", prefix+"\xff", "got", false)
	if len(got) > 200 || !strings.Contains(got, `[-目-]{+\xff+}`) {
		t.Errorf("lost single-byte change in %d-byte diff", len(got))
	}
}

func TestAdjacentChangesShareContext(t *testing.T) {
	a := strings.Repeat("same\n", 12) + "one\n" + strings.Repeat("between\n", 4) + "two\n" + strings.Repeat("more\n", 12)
	b := strings.NewReplacer("one", "first", "two", "second").Replace(a)
	got := diff(a, "a", b, "b", false)
	if strings.Count(got, "@@ -") != 1 || !strings.Contains(got, "@@ -10,12 +10,12 @@") || strings.Count(got, " between\n") != 4 {
		t.Error(got)
	}
}

func TestTypeOnlyDiff(t *testing.T) {
	type name string
	for _, s := range []string{strings.Repeat("x", 300), strings.Repeat("row\n", 100)} {
		got := diff(s, "a", name(s), "b", false)
		if !strings.Contains(got, "--- [string] a") || !strings.Contains(got, "+++ [assert.name] b") || strings.Contains(got, "@@") || strings.Contains(got, s) || !strings.Contains(got, "same text") {
			t.Error(got)
		}
	}
}

func TestLongCorruptedByte(t *testing.T) {
	for _, prefix := range []string{strings.Repeat("a", 4096), strings.Repeat("row\n", 100)} {
		got := diff(prefix+"id: 4021", "want", prefix+"id: 402\xb1", "got", false)
		if !strings.Contains(got, `402[-1-]{+\xb1+}`) || len(got) > 240 {
			t.Errorf("%.240s", got)
		}
	}
}

func TestShortHunkSpacing(t *testing.T) {
	if got := diff(1, "a", 2, "b", false); !strings.Contains(got, "@@ -1,1 +1,1 @@\n") {
		t.Error(got)
	}
}
