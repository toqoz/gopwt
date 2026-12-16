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
	if strings.Count(got, " shared line\n") != 6 || !strings.Contains(got, " …\n") ||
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
	short := strings.Repeat("x", 80)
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
		{"old\n" + strings.Repeat("keep\n", 100) + "AAA\n", "new\n" + strings.Repeat("keep\n", 100) + "BBB\n", []string{"old", "new", "…", "AAA", "BBB"}},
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
