package assert

import "fmt"

// Capture records a subexpression and passes its value back to the original
// Go expression. Only the generated code needs to call it.
func Capture[T any](r *Recorder, pos int, value T) T {
	r.record(pos, value)
	return value
}

// CaptureAddress records &x without reading x, even when rendering a failure.
// The address may belong to an atomic variable or a concurrently updated field.
func CaptureAddress[T any](r *Recorder, pos int, p *T) *T {
	r.record(pos, address{p})
	return p
}

type address struct{ ptr any }

func (a address) GoString() string { return fmt.Sprintf("(%T)(%p)", a.ptr, a.ptr) }
