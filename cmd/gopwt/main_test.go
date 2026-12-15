package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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
	exe := filepath.Join(t.TempDir(), "gopwt with spaces")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("building gopwt: %v\n%s", err, out)
	}
	tool := "-toolexec=\"" + exe + "\""
	run := func(binary string, status int, flags ...string) string {
		t.Helper()
		args := append([]string{"test", "-count=1", "-v"}, flags...)
		args = append(args, "./testdata/sample")
		cmd := exec.Command(binary, args...)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status || strings.Count(string(out), "sample initialized") != 1 {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
		return string(out)
	}
	const hint = "Run go tool gopwt test"
	plain := func() {
		t.Helper()
		out := run("go", 1, "-run=^TestFailure$")
		if !strings.Contains(out, hint) || strings.Contains(out, "+++ [int]") {
			t.Fatalf("unexpected plain assertion output:\n%s", out)
		}
	}
	plain()
	const lifetime = "-run=^TestRecorderLifetime$"
	run("go", 0, lifetime)
	run("go", 0, tool, lifetime)
	out := run("go", 1, tool)
	testCommonReports(t, out)
	for _, s := range []string{
		"--- PASS: TestLogicalTypes", "--- PASS: TestLogicalRecover", "logic_test.go:22: [FAIL Assertion]", "logic_test.go:24: [FAIL Assertion]",
		"plan_test.go:102: [FAIL Assertion]", "plan_test.go:107: [FAIL Assertion]", "-80\n        +71",
		"--- PASS: TestAliasWrites", "--- PASS: TestContextualBinding", "--- PASS: TestBinding", "--- PASS: TestTrace", "+++ [int] got\n", "-92\n        +86",
		"+++ [int] tt.want", "-42\n        +73", "+++ [int] got+double(tt.in)",
		"--- PASS: TestOrder", "+++ [time.Duration] 1<<shift", "+3.141592653589793", "+0.30000000000000004",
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
	for _, msg := range []string{"and", "or"} {
		_, body, found := strings.Cut(out, `fmt.Sprint("`+msg+`"))`+"\n")
		line, _, _ := strings.Cut(body, "\n")
		if !found || strings.Count(line, "|") != 7 {
			t.Errorf("missing %s operands: %q", msg, line)
		}
	}
	for _, s := range []string{hint, "continued after Require", "__gopwt", "gopwt: compiling original sources", "panic:", "unexpected call count"} {
		if strings.Contains(out, s) {
			t.Errorf("unexpected %q in instrumented output:\n%s", s, out)
		}
	}
	plain()

	observations := func(binary string) []string {
		var values []string
		// TestArithmetic fails deliberately. Compare the other results with
		// plain Go without assuming a particular order for ordinary reads.
		for line := range strings.SplitSeq(run(binary, 1, "-run=^Test(Order|Trace|Arithmetic|ArithmeticOrder|Interface.*|LogicalOrder|LogicalPanic)$"), "\n") {
			if strings.HasPrefix(line, "observed ") {
				values = append(values, line)
			}
		}
		return values
	}
	if normal, powered := observations("go"), observations(exe); len(normal) != 30 || !slices.Equal(normal, powered) {
		t.Fatalf("plain results %v changed to %v", normal, powered)
	}

	// Only the command prefix changes. Compare the complete diagnostics
	// before testing prints the elapsed time.
	const selectFailure = "-run=^TestFailure$"
	direct, _, _ := strings.Cut(run("go", 1, tool, selectFailure), "--- FAIL: TestFailure (")
	sub, _, _ := strings.Cut(run(exe, 1, selectFailure), "--- FAIL: TestFailure (")
	if !strings.Contains(direct, "+++ [int] Add(got, 2)") || direct != sub {
		t.Fatalf("direct output:\n%s\nsubcommand output:\n%s", direct, sub)
	}
	run(exe, 0, "-run=^TestEvaluation$")
	cmd := exec.Command(exe, "test", "-count=invalid")
	if out, err := cmd.CombinedOutput(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 2 || !strings.Contains(string(out), "-count") {
		t.Fatalf("expected go test usage error, got %v\n%s", err, out)
	}

	t.Run("legacy examples", func(t *testing.T) { testExamples(t, tool) })
	t.Run("wide calls", func(t *testing.T) { testWideCalls(t, tool) })

	// Include an ordinary .go file, so the compiler also receives Go's
	// generated coverage inputs alongside the original test files.
	out = run("go", 1, tool, "-cover", "-run=^TestFailure$")
	if !strings.Contains(out, "+42") || !strings.Contains(out, "coverage:") || strings.Contains(out, "TestExternal") {
		t.Errorf("unexpected -cover -run output:\n%s", out)
	}
}

func TestTestArgs(t *testing.T) {
	const exe = "C:\\Program Files\\gopwt.exe"
	const flag = "-toolexec=\"" + exe + "\""
	for _, tc := range []struct{ args, want []string }{
		{nil, []string{"test", flag}},
		{[]string{"-C", "my project", "./..."}, []string{"test", "-C", "my project", flag, "./..."}},
		{[]string{"-C=dir", "-json"}, []string{"test", "-C=dir", flag, "-json"}},
		{[]string{"--C", "dir"}, []string{"test", "--C", "dir", flag}},
		{[]string{"-C"}, []string{"test", "-C"}},
		{[]string{".", "-args", "-C", "a b"}, []string{"test", flag, ".", "-args", "-C", "a b"}},
	} {
		got, err := testArgs(exe, tc.args)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("testArgs(%q) = %q, %v, want %q", tc.args, got, err, tc.want)
		}
	}
}
