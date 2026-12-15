# When a failure report has less detail

All the assertions below still run. These examples use
[`go tool gopwt test`](../README.md#running-tests). The same rules apply
to `assert.OK` and `assert.Require`.

## No diagram

The wrapper looks for a direct assertion call in a `*_test.go` file.
Assigning the function to a variable hides that call from the wrapper.

```go
got, want := 3, 5
check := assert.OK
check(t, got == want)     // Plain failure
assert.OK(t, got == want) // Diagram and diff
```

An import alias such as `import check "github.com/ToQoz/gopwt/v3/assert"`
works. In that case `check.OK(t, got == want)` is still a direct call.

These calls also produce plain failures, even with the wrapper enabled.

| Example | How to get a diagram |
| --- | --- |
| `checkTotal(t, got, want)` calls `assert.OK(t, got == want)` in `helper.go` | Put the helper in `helper_test.go` if it is only used by tests. The location of the assertion matters. |
| `assert.OK(pair(t))` where `pair` returns `(*testing.T, bool)` | Pass the test handle and the condition separately, as in `assert.OK(t, got == want)`. |
| An assertion inside the function literal in `assert.OK(t, func() bool { … }())` | The wrapper rewrites the outer assertion only. Give the inner check its own statement outside the outer call. |

If **every** direct call has plain output, check the
[test command and compiler fallback](../README.md#how-it-works).
The plain failure message can suggest enabling the wrapper even when
you already used it.

## Only the boolean result

```go
got, want := 3, 5
ok := got == want
assert.OK(t, ok)
```

The only value available at this call is `false`. The same thing happens
when a test helper accepts a `bool` and calls `assert.OK(t, ok)` inside it.
Keep the comparison in the assertion, or pass both values to the helper
and compare them there.

## Values but no diff

A diff needs a top-level `==` or `reflect.DeepEqual` and both operand values.
For example, with `got, want := 3, 5` the following assertions all fail.

| Assertion | What the diagram shows |
| --- | --- |
| `assert.OK(t, got > want)` | Both numbers and `false`. The operator is `>`. |
| `assert.OK(t, ready && got == want)` with `ready == true` | Both numbers. The equality is nested inside `&&`. |
| The same assertion with `ready == false` | Only `ready` and the result of `&&`. Go skipped the comparison. |
| `assert.OK(t, slices.Equal(a, b))` with `a := []int{3}` and `b := []int{5}` | Both slices and the call result. A custom equality function also gets a diagram without a diff. |
| `if assert.OK(t, got == twice(2)); ready { … }` where `twice(2)` returns 4 | The call result and `false`. The header has no room for the assignment that would save `got` alongside the call. Put the assertion on its own line before the `if` to see both operands. |

Even a top-level `==` can lose the diff. In this example the operands
have interface types, so comparing them can panic for some dynamic values.
The wrapper keeps the comparison intact to avoid moving a possible panic
past the message call.

```go
var got, want any = 3, 5
i := 2
assert.OK(t, got == want, fmt.Sprintf("case %d", i)) // false and the message
```

If the message is independent of the comparison, compute it first.
The report then includes 3, 5 and the diff.

```go
msg := fmt.Sprintf("case %d", i)
assert.OK(t, got == want, msg)
```

With `got, want := 3, 5` both variables have type `int`, and the original
inline message works [without losing the diff](instrumentation.md#a-comparison-with-a-message).

## A missing intermediate value

```go
n, want := 3, 9
next := func() int { return 2 }
assert.OK(t, n+next() == want)
```

The report shows `next()` (2), the sum (5), `want` (9) and the diff.

```text
assert.OK(t, n+next() == want)
              ||      |  |
              ||      |  9
              ||      false
              |2
              5
--- [int] want
+++ [int] n+next()
@@ -1,1 +1,1@@
-9
+5
```

There is no marker under `n`. Recording it separately would force the read
ahead of `next()`. If you intend to call `next` first, make that order explicit.

```go
v := next()
assert.OK(t, n+v == want)
```

If `next` changes `n`, choosing an order can change the result.

Another example is `assert.OK(t, fmt.Sprintf(format, args()...) == "5")`.
Here the diagram can show the slice returned by `args()` and the formatted
string while omitting `format`. The wrapper keeps the slice expansion intact
and avoids forcing a read of `format` before `args()`. See the
[capture rules](instrumentation.md#where-a-value-can-be-recorded) for the
reason and other examples, including floating-point arithmetic.
