// Package assert checks Go expressions in tests. Run go tool gopwt test
// to include intermediate values in failure reports.
package assert

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type testingInterface interface {
	Helper()
	Error(args ...interface{})
	Skip(args ...interface{})
}

// OK reports a test error if ok is false.
// Run go tool gopwt test for intermediate values.
func OK(t *testing.T, ok bool, messages ...string) {
	if !ok {
		t.Helper()
		_ok(t, ok, callerLine(1), messages...)
	}
}

func _ok(t testingInterface, ok bool, callerLine string, messages ...string) {
	if ok {
		return
	}

	t.Helper()
	msg := `[FAIL Assertion] ` + callerLine + `

Run go tool gopwt test or go test -toolexec=gopwt to show intermediate values.
`

	if len(messages) > 0 {
		msg += "\nAssertionMessage:\n"
		for _, m := range messages {
			msg += "\t- " + m
		}
	}

	t.Error(msg)
}

// Require reports a test error and skips the rest of the test if ok is false.
func Require(t *testing.T, ok bool, messages ...string) {
	if !ok {
		t.Helper()
		_require(t, ok, callerLine(1), messages...)
	}
}

func _require(t testingInterface, ok bool, callerLine string, messages ...string) {
	if ok {
		return
	}

	t.Helper()
	_ok(t, ok, callerLine, messages...)
	t.Skip("skip by gopwt/assert.Require")
}

func callerLine(skip int) string {
	_, file, lnum, ok := runtime.Caller(skip + 1)

	if !ok {
		return ""
	}

	// With -trimpath the caller can be an import path. go test runs
	// the test binary in the package directory.
	if !filepath.IsAbs(file) && strings.HasSuffix(file, "_test.go") {
		file = filepath.Base(file)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}

	s := strings.Split(string(b), "\n")
	if len(s) <= lnum-1 {
		return ""
	}

	return strings.Trim(strings.Trim(s[lnum-1], " \n\t"), "\r\n")
}
