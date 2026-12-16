package sample

import (
	"fmt"
	"math"
	"testing"
	clock "time"

	"github.com/toqoz/gopwt/v3/assert"
)

type counter struct{ n int }

func (c *counter) bump() int { c.n++; return c.n }

// Go does not specify these outcomes. Compare the actual results between
// plain and instrumented builds instead of requiring a particular order.
func TestOrder(t *testing.T) {
	observe := func(value bool) bool {
		fmt.Println("observed", value)
		return true
	}
	n := 0
	inc := func() int { n++; return n }
	assert.OK(t, observe(n == inc()-1))
	c := counter{}
	assert.OK(t, observe(c.n+c.bump() == 1))
	xs := []int{0}
	set := func() int { xs[0] = 1; return 1 }
	assert.OK(t, observe(xs[0]+set() == 1))
	m := map[string]int{"a": 1}
	del := func() int { delete(m, "a"); return 0 }
	assert.OK(t, observe(m["a"]+del() == 1))
}

func TestNumbers(t *testing.T) {
	a, b, want := 0.1, 0.2, 0.3
	assert.OK(t, a+b == want)
	assert.OK(t, math.Pi == 3)
	var d clock.Duration = 3
	shift := 2
	assert.OK(t, 1<<shift == d)
}
