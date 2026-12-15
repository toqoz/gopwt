// https://github.com/toqoz/gopwt/issues/40
package main

import (
	"testing"

	. "github.com/toqoz/gopwt/v3/assert"
)

type myint int

const two myint = 2

func TestFoo(t *testing.T) {
	a := myint(6)
	OK(t, a == 3*two)
}
