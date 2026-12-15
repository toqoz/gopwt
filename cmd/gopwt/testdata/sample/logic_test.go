package sample

import (
	"fmt"
	"testing"

	"github.com/ToQoz/gopwt/v3/assert"
)

func TestLogicalReports(t *testing.T) {
	ready, got := true, 3
	next := func() int { return 2 }
	assert.OK(t, ready && got == next())
	assert.OK(t, !ready || got == next())
	assert.OK(t, got == next() && ready)
	assert.OK(t, (got == next() || ready) && got == 7)
	assert.OK(t, ready && (got == next() || got == 7))
	assert.OK(t, !ready && got == next())
	assert.OK(t, ready && got < next())
	assert.OK(t, ready && got+next() == 7)
	assert.OK(t, ready && got == next(), fmt.Sprint("extra"))
	assert.OK(t, ready && got ==
		next())
	assert.OK(t, ready && got == next(), "after multiline")
	assert.OK(t, ready && got == next(), func() string { got = 99; return "changed" }())
}

func TestLogicalTypes(t *testing.T) {
	ready := true
	shift := uint(63)
	high := func() count { return 1 << 63 }
	assert.OK(t, ready && 1<<shift == high())
	getFlag := func() flag { return true }
	assert.OK(t, ready && (shift > 0) == getFlag())
	expect := 42
	in := make(chan int, 1)
	in <- expect
	assert.OK(t, ready && expect == <-in)
	assert.OK(t, len(in) == 0)
	checkLogical(t, expect, func() int { return 42 })
	never := func() int { panic("unexpected evaluation") }
	assert.OK(t, ready || expect == never())
	assert.OK(t, !ready && expect == never() || ready)
	if assert.OK(t, ready && expect == double(21)); ready {
		defer assert.OK(t, ready && expect == double(21))
	}
	// The parameter type is hidden. Inline captures must still compile.
	int := 42
	assert.OK(t, ready && int == double(21))
}

func checkLogical[T comparable](t *testing.T, v T, next func() T) {
	ready := true
	assert.OK(t, ready && v == next())
}

func TestLogicalOrder(t *testing.T) {
	for _, ready := range []bool{false, true} {
		got, calls := 1, 0
		next := func() int { calls++; got = 2; return 2 }
		observe := func(ok bool) bool { fmt.Println("observed logical", ready, ok, calls, got); return true }
		assert.OK(t, observe(ready && got == next()))
		assert.OK(t, observe(ready || got != next()))
		m := map[string]int{"k": 1}
		del := func() int { delete(m, "k"); return 1 }
		assert.OK(t, observe(ready && m["k"] == del()))
		fmt.Println("observed map", len(m))
		v := triple{}
		mk := func() any { v.a++; return triple{} }
		assert.OK(t, observe(ready && v == mk()))
	}
}

func TestLogicalRecover(t *testing.T) {
	defer func() {
		ready, want := true, "from defer"
		assert.OK(t, ready && want == recover())
	}()
	panic("from defer")
}

func TestLogicalPanic(t *testing.T) {
	trace := ""
	defer func() { fmt.Println("observed logical panic", trace, recover()) }()
	ready := true
	var got any = []int{1}
	next := func() any { trace += "next"; return []int{1} }
	msg := func() string { trace += "msg"; return "message" }
	assert.OK(t, ready && got == next(), msg())
}
