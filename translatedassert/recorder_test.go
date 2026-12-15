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
				"message"
			if got := r.report([]string{"message"}); got != want {
				t.Errorf("report =\n%s\nwant\n%s", got, want)
			}
		})
	}
}
