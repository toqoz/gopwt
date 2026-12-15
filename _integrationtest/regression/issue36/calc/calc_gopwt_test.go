package calc_gopwt_test

import (
	"testing"

	"github.com/ToQoz/gopwt/assert"
)

func TestCalcAdd(t *testing.T) {
	result := Add(1, 2)
	assert.OK(t, 3 == result)
}

func Add(a, b int) int {
	return a + b
}
