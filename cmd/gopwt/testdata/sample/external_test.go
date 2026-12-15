package sample_test

import (
	. "github.com/ToQoz/gopwt/assert"
	"testing"
)

func TestExternal(t *testing.T) {
	x := 73
	OK(t,
		x == 0,
		"external",
	)
}
