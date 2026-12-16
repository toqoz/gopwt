package assert

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Resolve each recorded error once, only on failure. The diagram and the
// diff must use the same message even when Error has side effects.
type errorValue struct {
	typ, text   string
	nilReceiver bool
}

func describeError(err error) (e errorValue) {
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
	// Keep line breaks, but never write terminal escapes from Error verbatim.
	if !utf8.ValidString(e.text) || strings.ContainsFunc(e.text, func(r rune) bool {
		return r != '\n' && unicode.IsControl(r)
	}) {
		e.text = strconv.Quote(e.text)
	}
	return e
}

func (e errorValue) GoString() string {
	if e.nilReceiver {
		return e.text
	}
	return e.typ + ": " + e.text
}

func errorAndNil(a, b any) bool {
	_, ok := a.(errorValue)
	if !ok {
		return false
	}
	c, constant := b.(constantValue)
	return b == nil || constant && c.typ == "<nil>"
}
