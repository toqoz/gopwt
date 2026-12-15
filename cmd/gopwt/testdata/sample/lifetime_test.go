package sample

import (
	"runtime"
	"testing"
	"weak"

	"github.com/toqoz/gopwt/v3/assert"
)

// Use a pointer-containing object outside the tiny allocator. The GC must
// run in the same function as the assertion, before the next recorder Start.
func TestRecorderLifetime(t *testing.T) {
	type blob struct {
		next *blob
		data [32]byte
	}
	for _, require := range []bool{false, true} {
		obj := new(blob)
		wp := weak.Make(obj)
		if require {
			assert.Require(t, wp.Value() == obj)
		} else {
			assert.OK(t, wp.Value() == obj)
		}
		obj = nil
		runtime.GC()
		if wp.Value() != nil {
			t.Errorf("assertion retained its operand (require=%t)", require)
		}
	}
}
