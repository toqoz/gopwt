package translatedassert

import (
	"strings"
	"testing"
)

func TestRecorder(t *testing.T) {
	const source = "assert.OK(t, 値+1 == want)"
	for _, v := range []string{"a", "b", "c"} {
		t.Run(v, func(t *testing.T) {
			t.Parallel()
			r := Recorder{Source: source, Got: -1, Want: -1}
			r.Record(strings.Index(source, "want"), v)
			r.Record(strings.Index(source, "値"), 3)
			r.Record(strings.Index(source, "+"), 4)
			r.Record(strings.Index(source, "=="), false)
			want := source + "\n" +
				"             | |  |  |\n" +
				"             | |  |  \"" + v + "\"\n" +
				"             | |  false\n" +
				"             | 4\n" +
				"             3\n" +
				"Assertion messages:\n\t- message"
			if got := r.render([]string{"message"}, 0, false); got != want {
				t.Errorf("report =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestTerminalOutput(t *testing.T) {
	for _, color := range []bool{true, false} {
		t.Run(map[bool]string{true: "color", false: "plain"}[color], func(t *testing.T) {
			t.Parallel()
			r := Recorder{Source: "assert.OK(t, 価格 == 5, \"very long message\")"}
			r.Compare(strings.Index(r.Source, "価格"), "価格", strings.Index(r.Source, "5"), "5")
			r.Record(r.Got, 3)
			r.Literal(r.Want, "int", "5")
			report := r.render([]string{"very long message"}, 44, color)
			for _, part := range []string{"assert.OK(t, 価[omitted]...", "- very long message", "--- [int] 5", "+++ [int] 価格"} {
				if !strings.Contains(report, part) {
					t.Errorf("missing %q in %s", part, report)
				}
			}
			if strings.Contains(report, "\x1b[32m") != color || strings.Contains(report, "\x1b[31m") != color {
				t.Errorf("unexpected colors: %q", report)
			}
		})
	}
}
