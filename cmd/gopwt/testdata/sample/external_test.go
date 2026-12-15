package sample_test

import (
	. "github.com/toqoz/gopwt/v3/assert"
	"testing"
)

func TestExternal(t *testing.T) {
	x := 73
	OK(t,
		x == 0,
		"external",
	)
}

// The generated calls must not resolve to locals in a dot-importing file.
func TestShadowing(t *testing.T) {
	Capture, Recorder, CaptureAddress := 40, 1, 1
	OK(t, Capture+Recorder+CaptureAddress == 42)
	OK(t, &Capture == &Capture)
}
