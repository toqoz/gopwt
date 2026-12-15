package sample

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ToQoz/gopwt/v3/assert"
)

func double(n int) int { return n * 2 }

// Intentionally failing assertions. See TestToolExec for the expected values.
func TestDiagrams(t *testing.T) {
	tt := struct{ in, want int }{21, 73}
	got, want := 86, 92
	assert.OK(t, got == want, fmt.Sprintf("case %d", tt.in))
	assert.OK(t, tt.want == double(tt.in), fmt.Sprintf("row %d", tt.in))
	assert.OK(t, got < want && tt.in > tt.want, fmt.Sprint("and"))
	assert.OK(t, got > want || tt.in > tt.want, fmt.Sprint("or"))
	assert.OK(t, reflect.DeepEqual(tt.want, double(tt.in)))
	assert.OK(t, got+double(tt.in) == want, fmt.Sprint("sum"))
	assert.OK(t, got == double(tt.in), []string{"one", "two"}...)
}

func TestTrace(t *testing.T) {
	for _, op := range []string{"div", "rem", "shift", "interface", "nested"} {
		func() {
			log := ""
			defer func() { fmt.Println("observed", op, log, recover()) }()
			f := func() int { log += "f"; return 1 }
			g := func() int { log += "g"; return 0 }
			m := func() string { log += "m"; return "msg" }
			a := func() any { log += "a"; return []int{1} }
			switch op {
			case "div":
				assert.OK(t, f()/g() == 0, m())
			case "rem":
				assert.OK(t, f()%g() == 0, m())
			case "shift":
				assert.OK(t, g()<<-f() == 0, m())
			case "interface":
				assert.OK(t, a() == a(), m())
			case "nested":
				assert.OK(t, struct{ X any }{a()} == struct{ X any }{a()}, m())
			}
		}()
	}
	var trace string
	b := 1
	first := func() int { trace += "f"; return 0 }
	h := func() int { trace += "h"; b = 9; return 0 }
	add := func(a, b int) int { trace += "a"; return a + b }
	observe := func(x any) bool { fmt.Println("observed", x, trace); return true }
	assert.OK(t, observe(first()+add(b, h())))
	assert.OK(t, true || observe(add(b, h())))
	assert.OK(t, false && observe(add(b, h())) || true)
	fmt.Println("observed", trace)

	type state struct{ a, b, c int }
	var s state
	box := func(x any, _ int) any { return x }
	mutate := func() int { s.a++; return 0 }
	assert.OK(t, observe(box(s, mutate())))
	x, y, z := floats()
	assert.OK(t, observe(x*y+z))
}

//go:noinline
func floats() (float64, float64, float64) { return 1 + 0x1p-27, 1 - 0x1p-27, -1 }

func TestBinding(t *testing.T) {
	format := "%d-%d"
	args := func() []any { return []any{1, 2} }
	assert.OK(t, fmt.Sprintf(format, args()...) == "1-2")
	assert.OK(t, len(append([]any{3}, args()...)) == 3)
	n := 2
	next := func() int { return 1 }
	scale := func(a int, b int, c float64) float64 { return float64(a+b) * c }
	assert.OK(t, scale(n, next(), 2) == 6)
	// The comparison and shift need the parameter types.
	signed := func(x count, y int, z flag) bool { return x == 4 && bool(z) }
	assert.OK(t, signed(1<<n, next(), n == 2))
	defer func() {
		if assert.OK(t, recover() != nil, fmt.Sprint(n)); true {
		}
	}()
	panic("header")
}

func TestBoundStatements(t *testing.T) {
	trace := ""
	arg := func() *testing.T { trace += "t"; return t }
	next := func() int { trace += "n"; return 71 }
	messages := func() []string { trace += "m"; return []string{"spread"} }
	got := 71
	defer assert.OK(arg(), got == next(), messages()...)
	go assert.OK(arg(), got == next(), messages()...)
	if trace != "tnmtnm" {
		t.Fatal(trace)
	}
	assert.OK(
		t,
		got == double(40),
		fmt.Sprintf("multiline %d", got),
	)
	assert.OK(t, got == 93)
}

func TestContextualBinding(t *testing.T) {
	shift := uint(63)
	high := func() count { return 1 << 63 }
	assert.OK(t, 1<<shift == high(), fmt.Sprint("shift"))
	getFlag := func() flag { return true }
	assert.OK(t, (shift > 0) == getFlag(), fmt.Sprint("flag"))
	ready := true
	assert.OK(t, ready, fmt.Sprint("bool"))
}

// Keep one writer per variable. Another closure or an address taken here
// can change when the compiler copies the concrete operand.
type triple struct{ a, b, c int }

func TestInterfaceEqual(t *testing.T) {
	v := triple{}
	mk := func() any { v.a = 1; return triple{} }
	assert.OK(t, v == mk())
	fmt.Println("observed interface ==", t.Failed(), v.a)
}

func TestInterfaceNotEqual(t *testing.T) {
	v := triple{}
	mk := func() any { v.a = 1; return triple{} }
	assert.OK(t, v != mk())
	fmt.Println("observed interface !=", t.Failed(), v.a)
}

func TestInterfaceSum(t *testing.T) {
	x, y := byte(3), byte(2)
	mk := func() any { x, y = 9, 4; return byte(5) }
	assert.OK(t, x+y == mk())
	fmt.Println("observed interface sum", t.Failed(), x, y)
}

type marked interface{ mark() }

func (triple) mark() {}

func checkInterface[T interface {
	comparable
	marked
}](t *testing.T, changed T) {
	var v, zero T
	mk := func() marked { v = changed; return zero }
	assert.OK(t, v == mk())
}

func TestInterfaceGeneric(t *testing.T) {
	checkInterface(t, triple{a: 1})
	fmt.Println("observed generic interface", t.Failed())
}

func TestInterfaceShadow(t *testing.T) {
	v := triple{}
	mk := func() any { v.a = 1; return triple{} }
	any := 1 // The original result type cannot be named here.
	assert.OK(t, v == mk())
	fmt.Println("observed shadowed interface", t.Failed(), any)
}
