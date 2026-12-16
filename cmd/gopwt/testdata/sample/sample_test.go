package sample

import (
	"fmt"
	"reflect"
	"testing"

	check "github.com/toqoz/gopwt/v3/assert"
)

func init() { fmt.Println("sample initialized") }

type count uint64
type flag bool

func TestEvaluation(t *testing.T) {
	calls := 0
	next := func() int { calls++; return calls }
	for range 3 {
		check.OK(t, next()+1 == next())
	}
	check.OK(t, calls == 6)
	ch := make(chan int, 1)
	ch <- 42
	close(ch)
	check.OK(t, <-ch == 42)
	check.OK(t, calls == 6 || next() == 0)
	var p *int
	check.OK(t, !(p != nil && *p == 0))
	check.OK(t, calls == 6)

	var n count = 6
	check.OK(t, n == 2*3)
	check.OK(t, &n != nil)
	var f flag = true
	check.OK(t, (calls == 6) == f)
	shift := uint(3)
	check.OK(t, 1<<shift == n+2)
	__gopwt := 42
	check.OK(t, __gopwt == 42)
	{
		check := other{}
		check.OK(t, false)
	}
}

type other struct{}

func (other) OK(*testing.T, bool) {}

func TestFailure(t *testing.T) {
	got, want := 40, 99
	messages := []string{"a useful message"}
	check.OK(t, Add(got, 2) == want, messages...)
	check.Require(t, got == want, "required")
	t.Error("continued after Require")
}

func TestDetails(t *testing.T) {
	calls := 0
	next := func() int { calls++; return calls }
	check.OK(t, next() == next())
	if calls != 2 {
		t.Fatalf("unexpected call count %d", calls)
	}
	check.OK(t, reflect.DeepEqual([]int{14}, []int{17}))
	got := "actual"
	check.OK(t, got == "expected")
	var p *int
	check.OK(t, p != nil && *p == 0)
}

func TestSemantics(t *testing.T) {
	var ptr *[2]int
	check.OK(t, len(*ptr) == 2) // len must not dereference a nil array pointer.
	var mask uint64 = 1 << 63
	shift := uint(63)
	check.OK(t, mask == 1<<shift)
	check.OK(t, mask == 1<<63)
	check.OK(t, func(v flag) bool { return bool(v) }(mask > 0))
	a := [3]int{1, 2, 3}
	mutate := func(s []int) int { s[0]++; return s[0] }
	check.OK(t, mutate(a[1:]) == 3)
	check.OK(t, &a[1] == &a[:][1] && a[1] == 3)
	check.OK(t, reflect.DeepEqual([][]int{{a[1]}}, [][]int{{3}}))

	order := ""
	arg := func() *testing.T { order += "t"; return t }
	next := func() bool { order += "b"; return true }
	msg := func() string { order += "m"; return "message" }
	defer check.OK(arg(), next(), msg())
	go check.OK(arg(), next(), msg())
	if order != "tbmtbm" {
		t.Fatal("unexpected argument order", order)
	}
}

func TestOperands(t *testing.T) {
	xs := []int{80, 81, 82, 83}
	i, j, k := 1, 3, 4
	ptr := &i
	check.OK(t, len(xs[i:j:k]) == 42)
	check.OK(t, xs[i] == 42)
	check.OK(t, *ptr == 42)
}

func TestStatements(t *testing.T) {
	n := 5
	if check.OK(t, n == 701); true {
	}
	switch check.OK(t, n == 702); n {
	}
	for check.OK(t, n == 703); n == 5; check.OK(t, n == 704) {
		n++
	}
	n = 5
	defer check.OK(t, n == 705)
	n++
}

func TestRecover(t *testing.T) {
	defer func() {
		if check.OK(t, recover() != nil); true {
		}
	}()
	panic("recover me")
}

func checkArray[T ~[2]int](t *testing.T, a T) {
	mutate := func(s []int) int { s[0]++; return s[0] }
	check.OK(t, mutate(a[:]) == 1)
	check.OK(t, a[0] == 1)
}

func TestGenericArray(t *testing.T) {
	checkArray(t, [2]int{})
}

func TestParentheses(t *testing.T) {
	(check.OK)(t, 1 == 810)
	(check.OK(t, 1 == 811))
}

func TestContext(t *testing.T) {
	var mask count = 2
	shift := uint(63)
	check.OK(t, 1<<shift == mask)
	var named flag = false
	check.OK(t, (mask > 0) == named)
	live := true
	check.OK(t, live && false)
	check.OK(t, !live && true)
	check.OK(t, 1.000001 == 1.000002)
}
