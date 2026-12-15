package assert_test

import (
	"sync/atomic"
	"testing"

	"github.com/ToQoz/gopwt/v3/assert"
)

// Run with go tool gopwt test -race ./assert. Copying a whole struct or
// array, or dereferencing &n in a capture, races with the writer.
func TestConcurrentOperands(t *testing.T) {
	var s struct {
		ready bool
		other int
	}
	s.ready = true
	var a [64]int
	var n int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			s.other++
			a[1]++
			atomic.AddInt32(&n, 1)
		}
	}()
	for range 100 {
		assert.OK(t, s.ready)
		assert.OK(t, a[0] == 0)
		assert.OK(t, atomic.LoadInt32(&n) >= 0)
	}
	<-done
}
