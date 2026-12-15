package assert

import (
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	pvs := []posValuePair{
		{pos: 1, value: 2},
		{pos: 3, value: 2.5},
		{pos: 7, value: 5000},
	}
	e := format(pvs)
	o := trim(`
| |   |
| |   5000
| 2.5
2
`)

	if e != o {
		t.Errorf("(expected)%s != (got)%s\n", e, o)
	}
}

func TestFormat_String(t *testing.T) {
	pvs := []posValuePair{
		{pos: 1, value: "singleline"},
		{pos: 5, value: "multi\nline\n-2"},
		{pos: 9, value: "multi\nline"},
	}
	e := format(pvs)
	o := trim(`
|   |   |
|   |   "multi
|   |   line"
|   "multi
|   line
|   -2"
"singleline"
`)

	if e != o {
		t.Errorf("(expected)\n%s", e)
		t.Errorf("(got)\n%s", o)
	}

	pvs = []posValuePair{
		{pos: 1, value: "a"},
		{pos: 3, value: "tab\t"},
		{pos: 5, value: "tab	"},
		{pos: 10, value: "vtab\v"},
	}
	e = format(pvs)
	o = trim(`
| | |    |
| | |    "vtab\v"
| | "tab\t"
| "tab\t"
"a"
`)
	if e != o {
		t.Errorf("(expected)%s != (got)%s\n", e, o)
	}
}

func TestTruncate(t *testing.T) {
	e := "to..."
	o := truncate("toqoz", 5, "...")
	if e != o {
		t.Errorf("(expected)%s != (got)%s\n", e, o)
	}

	e = " t..."
	o = truncate(" toqoz", 5, "...")
	if e != o {
		t.Errorf("(expected)%s != (got)%s\n", e, o)
	}
}

func trim(s string) string {
	return strings.TrimPrefix(s, "\n")
}
