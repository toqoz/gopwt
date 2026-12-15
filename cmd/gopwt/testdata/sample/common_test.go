package sample

import (
	"bytes"
	"fmt"
	"maps"
	seq "slices"
	"testing"

	a "github.com/toqoz/gopwt/v3/assert"
)

type pretend struct{}

func (pretend) Equal(x, y int) bool { return x == y }

func TestComparisons(t *testing.T) {
	got, want := 3, 5
	ready := true
	left, right := []int{3}, []int{5}
	a.OK(t, ready && got == want)
	a.OK(t, ready && got == 17)
	a.OK(t, ready && 12 == 15)
	a.OK(t, ready && (12 == 15 || 3 == 7))
	a.OK(t, !ready && (12 == 15 || 3 == 7))
	a.OK(t, ready && &got == nil)
	a.OK(t, ready && seq.Equal(left, right))
	a.OK(t, seq.Equal[[]int, int](left, right))
	a.OK(t, bytes.Equal([]byte{3}, []byte{5}))
	a.OK(t, maps.Equal(map[int]int{0: 3}, map[int]int{0: 5}))
	a.OK(t, got == want && got == 17)
	a.OK(t, got == want || got == 17)
	s, other := "a long string ending in dog", "a long string ending in cat"
	a.OK(t, s == other || seq.Equal(left, right) || got == want)
	a.OK(t, (got == want || ready) && got == 17)
	a.OK(t, got == got && !ready)
	a.OK(t, !ready && got == want)
	a.OK(t, !ready && seq.Equal(left, right))
	skipped := func() int { panic("unexpected evaluation") }
	a.OK(t, !ready && skipped() == 17)
	a.OK(t, pretend{}.Equal(got, want))
	a.OK(t, !(got == got))
	ok := got == want
	a.OK(t, ok)
}

func TestAliases(t *testing.T) {
	got, want := 3, 5
	check := a.OK
	check(t, got == want)
	var again = a.OK
	if again(t, got == want); true {
	}
	{
		a := pretend{}
		check(t, a.Equal(got, want))
	}
	var must = a.Require
	must(t, got == want)
	t.Error("continued after Require")
}

func TestAliasWrites(t *testing.T) {
	var calls int
	stub := func(*testing.T, bool, ...string) { calls++ }
	f := a.OK
	f = stub
	f(t, false)
	g := a.OK
	func() { g = stub }()
	g(t, false)
	h := a.OK
	ptr := &h
	*ptr = stub
	h(t, false)
	i := a.OK
	for _, i = range []func(*testing.T, bool, ...string){stub} {
		i(t, false)
	}
	j := a.OK
	j, _ = stub, 0
	j(t, false)
	if calls != 5 {
		t.Fatal("alias rewritten despite reassignment", calls)
	}
}

func TestArithmetic(t *testing.T) {
	n, want := 3, 9
	next := func() int { return 2 }
	a.OK(t, n+next() == want)
	a.OK(t, (n+next())*2 == want, fmt.Sprint("nested"))
	a.OK(t, want == n-next())
	var mask count = 3
	inc := func() count { return 2 }
	a.OK(t, mask+inc() == count(7))
	a.OK(t, (n+next())&7 == want)
	a.OK(t, (n+next())/2 == want)
	x, y := byte(3), byte(2)
	update := func() byte { return 4 }
	boxed := func() any { return byte(4) }
	a.OK(t, x+y == update())
	a.OK(t, x+y == boxed())
}

func TestArithmeticOrder(t *testing.T) {
	n, want := 3, 9
	calls := 0
	next := func() int { calls++; n = 4; want = 6; return 2 }
	a.OK(t, n+next() == want)
	fmt.Println("observed sum", t.Failed(), calls, n, want)
}
