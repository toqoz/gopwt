// https://github.com/ToQoz/gopwt/issues/33
package main

import (
	"testing"

	"github.com/ToQoz/gopwt/v3/assert"
)

type myint int

const two myint = 2

func TestFoo(t *testing.T) {
	a := myint(6)
	assert.OK(t, a == 3*two)
}
