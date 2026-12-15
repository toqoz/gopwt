package assert

// Capture records a subexpression and passes its value back to the original
// Go expression. Only the generated code needs to call it.
func Capture[T any](r *Recorder, pos int, value T) T {
	r.record(pos, value)
	return value
}

// CaptureAddress observes an addressable operand without replacing it with a
// copy. In particular, &x must still point at x, and slicing an array must
// still share its backing store.
func CaptureAddress[T any](r *Recorder, pos int, p *T) *T {
	r.record(pos, *p)
	return p
}
