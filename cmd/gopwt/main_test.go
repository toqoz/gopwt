package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the real go command, including -V=full, the build cache, and
// packages compiled both as part of a test and as an external test.
func TestToolExec(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a separate test package")
	}
	t.Setenv("GOFLAGS", "")
	exe := filepath.Join(t.TempDir(), "gopwt")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("building gopwt: %v\n%s", err, out)
	}
	tool := "-toolexec=\"" + exe + "\""
	run := func(fail bool, flags ...string) string {
		t.Helper()
		args := append([]string{"test", "-count=1", "-v"}, flags...)
		args = append(args, "./testdata/sample")
		cmd := exec.Command("go", args...)
		out, err := cmd.CombinedOutput()
		if (err != nil) != fail || strings.Count(string(out), "sample initialized") != 1 {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
		return string(out)
	}
	const hint = "Run go test -toolexec=gopwt"
	plain := func() {
		t.Helper()
		out := run(true, "-run=^TestFailure$")
		if !strings.Contains(out, hint) || strings.Contains(out, "+++ [int] got") {
			t.Fatalf("unexpected plain assertion output:\n%s", out)
		}
	}
	plain()
	out := run(true, tool)
	for _, s := range []string{
		"--- PASS: TestEvaluation", "sample_test.go:54: [FAIL Assertion]",
		"check.OK(t, Add(got, 2) == want, messages...)", "a useful message",
		"-99\n        +42", "required", "skip by gopwt/assert.Require",
		"external_test.go:10: [FAIL Assertion]", "        73\n",
		"--- [string] want", "--- [[]int] want", "(*int)(nil)", "-2\n        +1",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in instrumented output:\n%s", s, out)
		}
	}
	for _, s := range []string{hint, "continued after Require", "__gopwt", "panic:", "unexpected call count"} {
		if strings.Contains(out, s) {
			t.Errorf("unexpected %q in instrumented output:\n%s", s, out)
		}
	}
	plain()

	// Include an ordinary .go file, so the compiler also receives Go's
	// generated coverage inputs alongside the original test files.
	out = run(true, tool, "-cover", "-run=^TestFailure$")
	if !strings.Contains(out, "+42") || !strings.Contains(out, "coverage:") || strings.Contains(out, "TestExternal") {
		t.Errorf("unexpected -cover -run output:\n%s", out)
	}
}
