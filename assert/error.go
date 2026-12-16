package assert

import (
	"fmt"
	"reflect"
)

// Error methods can have side effects. Share the result for repeated
// references to the same pointer, scoped to this failure. Other errors
// can be non-comparable or equal without sharing an identity.
func describeErrors(values []posValuePair) {
	seen := make(map[error]errorValue)
	for i, v := range values {
		err, ok := v.value.(error)
		if !ok {
			continue
		}
		if reflect.TypeOf(err).Kind() != reflect.Pointer {
			values[i].value = describeError(err)
			continue
		}
		e, found := seen[err]
		if !found {
			e = describeError(err)
			seen[err] = e
		}
		values[i].value = e
	}
}

type errorValue struct {
	raw         error
	typ, text   string
	nilReceiver bool
}

func describeError(err error) (e errorValue) {
	e.raw = err
	e.typ = fmt.Sprintf("%T", err)
	v := reflect.ValueOf(err)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if v.IsNil() {
			e.nilReceiver = true
			e.text = "(" + e.typ + ")(nil)"
			return e
		}
	}

	defer func() {
		if recover() != nil {
			e.text = "<Error() panicked>"
		}
	}()
	e.text = err.Error()
	return e
}

func (e errorValue) GoString() string {
	if e.nilReceiver {
		return e.text
	}
	text := e.text
	if needsEscape(text) {
		text = escapeLines(text)
	}
	return e.typ + ": " + text
}

func errorAndNil(a, b any) bool {
	_, ok := a.(errorValue)
	if !ok {
		return false
	}
	c, constant := b.(constantValue)
	return b == nil || constant && c.typ == "<nil>"
}
