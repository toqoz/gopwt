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
	t.Setenv("GOPWT_DEBUG", "")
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
		if !strings.Contains(out, hint) || strings.Contains(out, "+++ [int]") {
			t.Fatalf("unexpected plain assertion output:\n%s", out)
		}
	}
	plain()
	out := run(true, tool)
	for _, s := range []string{
		"--- PASS: TestEvaluation", "--- PASS: TestSemantics", "--- PASS: TestShadowing",
		"--- PASS: TestRecover", "--- PASS: TestGenericArray", "--- [int] 810", "--- [int] 811",
		"+++ [sample.count] 1<<shift", "+9223372036854775808", "+++ [sample.flag] (mask > 0)",
		"live && false)\n                    |    |  |", "!live && true)\n                    ||    |\n",
		"-1.000002\n        +1.000001",
		"--- [int] 42", "+++ [int] *ptr", "[]int{80, 81, 82, 83}", "[]int{81, 82}",
		"--- [int] 701", "--- [int] 702", "--- [int] 703", "--- [int] 704",
		"[FAIL Assertion] sample_test.go:", "-705\n        +5", "Assertion messages:",
		"sample_test.go:54: [FAIL Assertion]",
		"check.OK(t, Add(got, 2) == want, messages...)", "a useful message",
		"-99\n        +42", "required", "skip by gopwt/assert.Require",
		"external_test.go:10: [FAIL Assertion]", "        73\n",
		"--- [string] \"expected\"", "--- [[]int] []int{17}", "(*int)(nil)", "-2\n        +1",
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
	t.Run("legacy examples", func(t *testing.T) { testExamples(t, tool) })

	// Include an ordinary .go file, so the compiler also receives Go's
	// generated coverage inputs alongside the original test files.
	out = run(true, tool, "-cover", "-run=^TestFailure$")
	if !strings.Contains(out, "+42") || !strings.Contains(out, "coverage:") || strings.Contains(out, "TestExternal") {
		t.Errorf("unexpected -cover -run output:\n%s", out)
	}
}
