package assert

import (
	"strings"
	"testing"
)

func TestRecorderReleasesCaptures(t *testing.T) {
	for _, check := range []struct {
		name string
		call func(*Recorder, *testing.T, bool, ...string)
	}{
		{"OK", (*Recorder).OK},
		{"Require", (*Recorder).Require},
	} {
		t.Run(check.name, func(t *testing.T) {
			var r Recorder
			r.Start("ready && a == b", "").Compare(9, "a", 14, "b", 11)
			Capture(&r, 9, new(int))
			check.call(&r, t, true)
			if r.values != nil || r.branches != nil {
				t.Fatal("recorder kept data after a completed assertion")
			}
		})
	}
}

func TestRecorder(t *testing.T) {
	const source = "assert.OK(t, 値+1 == want)"
	for _, v := range []string{"a", "b", "c"} {
		t.Run(v, func(t *testing.T) {
			t.Parallel()
			var r Recorder
			r.Start(source, "")
			r.record(strings.Index(source, "want"), v)
			r.record(strings.Index(source, "値"), 3)
			r.record(strings.Index(source, "+"), 4)
			r.record(strings.Index(source, "=="), false)
			want := source + "\n" +
				"             | |  |  |\n" +
				"             | |  |  \"" + v + "\"\n" +
				"             | |  false\n" +
				"             | 4\n" +
				"             3\n" +
				"Assertion messages:\n    - message"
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
			r := Recorder{source: "assert.OK(t, 価格 == 5, \"very long message\")"}
			r.Compare(strings.Index(r.source, "価格"), "価格", strings.Index(r.source, "5"), "5")
			r.record(r.got, 3)
			r.Literal(r.want, "int", "5")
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

func TestConsecutiveDiffs(t *testing.T) {
	const prefix = "the quick brown fox jumps over the lazy "
	var r Recorder
	r.Start("a == b || c == d || e == f", "").
		Compare(0, "a", 5, "b", 2).
		Compare(10, "c", 15, "d", 12).
		Compare(20, "e", 25, "f", 22)
	for i, pair := range [][2]any{{prefix + "dog", prefix + "cat"}, {3, 5}, {"end", "start"}} {
		c := r.branches[i]
		r.record(c.got, pair[0])
		r.record(c.want, pair[1])
		r.record(c.whenFalse[0], false)
	}

	for _, color := range []bool{false, true} {
		report := r.render(nil, 0, color)
		reset := ""
		if color {
			reset = "\x1b[39m"
		}
		for _, boundary := range []string{
			"{+dog+}" + reset + "\n--- [int] d\n",
			"+3" + reset + "\n--- [string] f\n",
		} {
			if !strings.Contains(report, boundary) {
				t.Errorf("missing boundary %q in %q", boundary, report)
			}
		}
	}
}

func TestAddressIsNotDereferenced(t *testing.T) {
	type data struct{ Secret string }
	x := data{Secret: "must not be read"}
	y := data{}
	var r Recorder
	r.Start("&x == &y", "").Compare(0, "&x", 6, "&y")
	if CaptureAddress(&r, 0, &x) != &x || CaptureAddress(&r, 6, &y) != &y {
		t.Fatal("address changed")
	}
	got := r.render(nil, 0, false)
	if strings.Contains(got, x.Secret) || !strings.Contains(got, "-(*assert.data)(0x") || !strings.Contains(got, "+(*assert.data)(0x") {
		t.Fatal(got)
	}
}

func TestFloatPrecision(t *testing.T) {
	type amount float64
	for _, v := range []struct {
		value any
		want  string
	}{
		{amount(0.30000000000000004), "0.30000000000000004"},
		{float64(0.3), "0.3"},
		{float32(0.3), "0.3"},
	} {
		if got := formatValueForDiff(v.value); got != v.want {
			t.Errorf("%T formatted as %s, want %s", v.value, got, v.want)
		}
	}
}
