package main

import (
	"os/exec"
	"strings"
	"testing"
)

// Run the original examples as a client would. Each case fails on purpose.
// Check the number of diagram markers, a diagnostic detail and the diff label.
// Pointer addresses and timing vary from run to run.
func testExamples(t *testing.T, tool string) {
	t.Helper()
	out, err := exec.Command("go", "test", "-count=1", tool, "-skip=^TestSum$", "../../_example").CombinedOutput()
	cases := []struct {
		markers int
		detail  string
		want    string
	}{
		{3, "- receiver should not be nil", ""},
		{1, "+++ [int] 1", "[int] 2"},
		{1, "+++ [int] 3", "[int] 4"},
		{1, "+a", "[string] \"b\""},
		{1, "-2", "[int] 2"},
		{5, "+++ [int] a+c", "[int] b"},
		{7, "+++ [int] (a+c)+a", "[int] b"},
		{2, "+foo", "[string] \"bar\""},
		{3, "+++ [int] +1", "[int] -1"},
		{5, "(*string)(0x", "[*string] &b"},
		{3, "(chan int)(0x", "[int] 0"},
		{1, "supers[-u-]{+o+}per", "[string] \"supersuper\""},
		{3, "bar[-2-]", "[string] expected"},
		{3, "-<div>", "[string] expected"},
		{5, "\"b--------key\": \"b------value\"", "[map[string]string] map[string]string{"},
		{4, "[]int{1, 2}", "[int] 3"},
		{4, "Name: \"foo{+------x+}\"", "[struct { Name string }] struct{ Name string }{\"foo\"}"},
		{4, "Name: \"foo{+------x+}\"", "[struct { Name string }] struct{ Name string }{Name: \"foo\"}"},
		{4, "|   |   |   true", ""},
		{7, "-7\n        +3", "[int] incl()+incl()"},
		{3, "-6\n        +5", "[int] incl()"},
		{3, "-8\n        +7", "[int] incl()"},
		{3, "-10\n        +9", "[int] incl()"},
		{3, "-12\n        +11", "[int] incl()"},
		{7, "|  16", ""},
		{3, "+++ [int] incl2(incl2(2))", "[int] 10"},
		{3, "sql: no rows in result set", "[*errors.errorString] fmt.Errorf(\"error\")"},
		{3, "user{name:\"gopwt\"}", "[string] \"no-name\""},
	}
	reports := strings.Split(string(out), "[FAIL Assertion]\n")[1:]
	if err == nil || len(reports) != len(cases) {
		t.Fatalf("expected %d failures, got %d: %v\n%s", len(cases), len(reports), err, out)
	}
	for i, c := range cases {
		report := reports[i]
		markers := 0
		for line := range strings.SplitSeq(report, "\n") {
			if strings.Trim(line, " |") == "" {
				markers += strings.Count(line, "|")
			}
		}
		_, label, diff := strings.Cut(report, "--- [")
		if markers != c.markers || !strings.Contains(report, c.detail) || diff != (c.want != "") ||
			(diff && (!strings.HasPrefix("["+label, c.want) || !strings.Contains(report, "+++ ["))) {
			t.Errorf("example %d: want %+v, got %d markers\n%s", i+1, c, markers, report)
		}
	}
}
