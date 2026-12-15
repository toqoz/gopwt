package sample

import (
	"fmt"
	"reflect"
	"testing"

	check "github.com/ToQoz/gopwt/assert"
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
