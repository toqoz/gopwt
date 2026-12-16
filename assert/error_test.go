package assert

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"
)

type fileError struct {
	calls int
	path  string
}

func (e *fileError) Error() string {
	e.calls++
	return "open " + e.path + ": permission denied"
}

type brokenError struct{}

func (brokenError) Error() string { panic("boom") }

type nilError []byte

func (nilError) Error() string { panic("nil receiver") }

func errorReport(a, b any) string {
	var r Recorder
	r.Start("a == b", "").Compare(0, "a", 5, "b")
	r.record(0, a)
	r.record(3, false)
	r.record(5, b)
	return r.render(nil, 0, false)
}

func TestErrorDiagnostics(t *testing.T) {
	a, b := &fileError{path: "one"}, &fileError{path: "two"}
	got := errorReport(a, b)
	for _, part := range []string{
		"*assert.fileError: open one: permission denied",
		"--- [*assert.fileError] b", "+++ [*assert.fileError] a", "@@",
	} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q in %s", part, got)
		}
	}
	if a.calls != 1 || b.calls != 1 || strings.Contains(got, "calls:") {
		t.Fatalf("calls: %d, %d\n%s", a.calls, b.calls, got)
	}
	same := errorReport(errors.New("missing"), errors.New("missing"))
	if !strings.Contains(same, "same error message") || strings.Contains(same, "@@") {
		t.Fatalf("unexplained error mismatch:\n%s", same)
	}
}

func TestErrorNil(t *testing.T) {
	err := fmt.Errorf("read: %w", errors.New("EOF"))
	for _, got := range []string{errorReport(err, nil), errorReport(constantValue{"<nil>", "<nil>"}, err)} {
		if !strings.Contains(got, "read: EOF") || strings.Contains(got, "--- [") {
			t.Errorf("expected message without a nil diff:\n%s", got)
		}
	}
	if got := errorReport(1, nil); !strings.Contains(got, "--- [") {
		t.Errorf("unrelated diff removed:\n%s", got)
	}
}

func TestErrorFallbacks(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{(*fileError)(nil), "(*assert.fileError)(nil)"},
		{nilError(nil), "(assert.nilError)(nil)"},
		{brokenError{}, "assert.brokenError: <Error() panicked>"},
	} {
		got := errorReport(tc.err, nil)
		if !strings.Contains(got, tc.want) || strings.Contains(got, "@@") {
			t.Errorf("missing %q in %s", tc.want, got)
		}
	}
}

func TestErrorMessageLines(t *testing.T) {
	err := errors.New("read \"C:\\new\"\nsecond line")
	got := errorReport(nil, err)
	if !strings.Contains(got, "read \"C:\\new\"\n|  | second line") {
		t.Fatalf("incorrect continuation:\n%s", got)
	}
	if got := errorReport(errors.New("bad\x1b[0m"), nil); strings.Contains(got, "\x1b") {
		t.Fatalf("unescaped control code: %q", got)
	}
}

func TestPassingAssertionDoesNotFormatErrors(t *testing.T) {
	var r Recorder
	err := &fileError{}
	r.Start("err != nil", "")
	r.record(0, err)
	r.OK(t, true)
	if err.calls != 0 {
		t.Fatalf("successful assertion called Error %d times", err.calls)
	}
}

type validationError struct {
	Field string
	Code  int
}

func (v validationError) Error() string { return "invalid " + v.Field }

func TestErrorDetails(t *testing.T) {
	a, b := validationError{"name", 2}, validationError{"name", 1}
	for _, got := range []string{errorReport(a, b), errorReport(&a, &b)} {
		if strings.Count(got, "invalid name") != 2 || !strings.Contains(got, "Code:") || !strings.Contains(got, "[-1-]{+2+}") {
			t.Error(got)
		}
	}
}

func TestErrorConstant(t *testing.T) {
	c := constantValue{"syscall.Errno", fmt.Sprint(uintptr(syscall.ENOENT))}
	for _, pair := range [][2]any{{syscall.EACCES, c}, {c, syscall.EACCES}} {
		got := errorReport(pair[0], pair[1])
		_, body, _ := strings.Cut(got, "@@")
		if !strings.Contains(body, c.repr) || !strings.Contains(body, fmt.Sprint(uintptr(syscall.EACCES))) || strings.Contains(body, syscall.EACCES.Error()) {
			t.Error(got)
		}
	}
}

func TestErrorControlCharacters(t *testing.T) {
	got := errorReport(errors.New("compile failed:\n\tmain.go:4\r\x1b"), errors.New("compile failed:\n    main.go:3"))
	if !strings.Contains(got, "compile failed:\n"+`\tmain.go:4\r\x1b`) || strings.ContainsAny(got, "\x1b\r\t") || strings.Contains(got, `"compile failed`) {
		t.Error(got)
	}
}

func TestSharedErrorPointer(t *testing.T) {
	err := &fileError{path: "test"}
	for i := 1; i <= 2; i++ {
		var r Recorder
		r.Start("err == nil || err == other", "").Compare(0, "err", 7, "nil", 4).Compare(14, "err", 21, "other", 18)
		r.record(0, err)
		r.record(4, false)
		r.record(7, nil)
		r.record(14, err)
		r.record(18, false)
		r.record(21, errors.New("other"))
		got := r.render(nil, 0, false)
		if err.calls != i || strings.Count(got, "*assert.fileError: open test") != 2 {
			t.Errorf("called %d times:\n%s", err.calls, got)
		}
	}
}

func TestErrorQuotesAndPaths(t *testing.T) {
	const prefix = "compile:\n\t" + `"C:\Users\alice\main.go"`
	got := errorReport(errors.New(prefix+": line 2"), errors.New(prefix+": line 1"))
	if strings.Count(got, `"C:\Users\alice\main.go"`) != 3 || !strings.Contains(got, `\t"C:\Users\alice\main.go"`) {
		t.Error(got)
	}
}
