# When a failure report has less detail

All the assertions below still run. These examples use
[`go tool gopwt test`](../README.md#running-tests). The same rules apply
to `assert.OK` and `assert.Require`.

## No diagram

A local alias initialized directly from `assert.OK` or `assert.Require` can
produce the same diagram as a direct call.

```go
got, want := 3, 5
check := assert.OK
check(t, got == want) // Diagram and diff
```

If the function can change, gopwt leaves the call alone. For example,
this assertion has plain output even when `fatal` is false.

```go
check := assert.OK
if fatal {
    check = assert.Require
}
check(t, got == want)
```

Taking the address of `check`, assigning to it inside a closure, or
receiving the function as a parameter also prevents static resolution.
Package variables, variables of a defined function type and chains such
as `second := check` are left alone.
An import alias such as `import check "github.com/toqoz/gopwt/v3/assert"`
works because `check.OK(t, got == want)` is a direct call.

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

## Byte slices and UTF-8

Byte slices appear as `[]byte("hello")`. Named slices keep their type name.
The diagram uses Go literals, including `[]byte("hello\x00")`.
Diffs match the original text before escaping individual bytes. Quotes,
paths and shared indentation stay readable even when entire lines change.

For whole-line replacements, gopwt compares indentation and internal
spacing separately across the block. A tab used in both inputs stays a
tab, even in a large TSV file. If the other side has no spacing in that
part, the original spacing stays visible too. Switching from tabs to
spaces makes the tabs appear as `\t`.

The goal is to keep text readable while making ambiguous changes visible.
Across all hunks, gopwt compares removed and added lines after collapsing
whitespace runs and ignoring zero-width joiners. When different lines
match, it escapes the runs that differ. If all matching lines use the
same single character for indentation, their depth stays visible as
ordinary indentation. Joiners in emoji stay intact unless they need to
be shown to distinguish lines.

For example, if only the first tab in `id<TAB>name<TAB>age`
changes to spaces, the second tab remains intact. If the values also
change, the diff may leave a changed separator unmarked when other rows
still use it. Inline character diffs highlight spacing changes directly.

Trailing whitespace is visible, including whitespace-only lines and
empty final TSV fields. An escaped ASCII space appears as `\x20`, a wide
space as `\u3000` and a zero-width joiner as `\u200d`. Invalid bytes and
terminal controls are always escaped. A literal `\t` appears as `\\t`
when the same report uses `\t` to represent a tab.

If at least a quarter of the bytes in either slice are invalid UTF-8 or
control characters (except tabs and line endings), both sides use hex.
This is a heuristic. Fully printable binary data can look like text.
When one slice is empty, the diff shows `[]byte(nil)` or `[]byte{}` and
keeps the other side readable, including line breaks in text.

## When a diff appears

A diff needs both operand values. gopwt recognizes `==`, `reflect.DeepEqual`,
`slices.Equal`, `bytes.Equal` and `maps.Equal`. For example, with
`got, want := 3, 5` the following assertions all fail.

| Assertion | What the report shows |
| --- | --- |
| `assert.OK(t, got > want)` | Both numbers and `false`. Ordering comparisons have no diff. |
| `assert.OK(t, ready && got == want)` with `ready == true` | A diff for `got == want`. |
| The same assertion with `ready == false` | Only `ready` and the result of `&&`. Go skipped the comparison. |
| `assert.OK(t, got == want \|\| got == 7)` | Both comparisons failed. The report shows two diffs. |
| `assert.OK(t, slices.Equal(a, b))` with `a := []int{3}` and `b := []int{5}` | Both slices and a diff. A user-defined `Equal` function gets a diagram without a diff. |
| `if assert.OK(t, got == twice(2)); ready { … }` where `twice(2)` returns 4 | The call result and `false`. The header has no room for the assignment that would save `got` alongside the call. Put the assertion on its own line before the `if` to see both operands. |

### A conditionally evaluated comparison with a function call

```go
ready, got := true, 3
next := func() int { return 2 }
assert.OK(t, ready && got == next())  // Diff between 3 and 2
assert.OK(t, !ready && got == next()) // No call to next and no diff
```

The first assertion [records both operands together](instrumentation.md#comparisons-inside-short-circuit-expressions)
inside the right branch. The second assertion skips that branch.

In the following example a local variable shadows the type name `int`.
The wrapper cannot use that name in the generated function signature,
so the report shows the result of `next()` but omits the left operand
and the diff. Renaming the local variable restores both.

```go
int := 3
assert.OK(t, ready && int == next())
```

In `ready && slices.Equal(s, f())`, both arguments can be
[recorded together](instrumentation.md#recording-arguments-together)
inside the call, so the diff is available if the call runs and fails.

### A comparison that can panic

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

Compare two integer expressions that differ by a single operator.

```go
n, want := 3, 9
next := func() int { return 2 }
assert.OK(t, n+next() == want)
assert.OK(t, n/next() == want)
```

For addition the diagram shows `n`, the result of `next()`, the sum and
`want`. For division the diff remains, but there is no marker under `n`.

```text
assert.OK(t, n+next() == want)
             |||      |  |
             |||      |  9
             |||      false
             ||2
             |5
             3
--- [int] want
+++ [int] n+next()
@@ -1,1 +1,1@@
-9
+5

assert.OK(t, n/next() == want)
              ||      |  |
              ||      |  9
              ||      false
              |2
              1
--- [int] want
+++ [int] n/next()
@@ -1,1 +1,1@@
-9
+1
```

The wrapper keeps division intact when the divisor could be zero.
Recording `n` separately would force the read ahead of `next()`. If you
intend to call `next` first, make that order explicit.

```go
v := next()
assert.OK(t, n/v == want)
```

If `next` changes `n`, choosing an order can change the result.

The return type of a call can also affect which values are available.
With `x, y := byte(3), byte(2)`, consider `assert.OK(t, x+y == update())`.
If `update` returns `byte(4)` as a `byte`, the report includes both inputs,
their sum and the return value. If it returns the same value as `any`, the
report still compares 5 and 4, but omits the individual inputs. The
[interface conversion](instrumentation.md#comparisons-with-an-interface)
must apply to the sum. This example assumes `update` leaves both inputs
unchanged.

Another example is `assert.OK(t, fmt.Sprintf(format, args()...) == "5")`.
Here the diagram can show the slice returned by `args()` and the formatted
string while omitting `format`. The wrapper keeps the slice expansion intact
and avoids forcing a read of `format` before `args()`. See the
[capture rules](instrumentation.md#where-a-value-can-be-recorded) for the
reason and other examples, including floating-point arithmetic.

## Long values

For strings and byte slices wider than 120 display columns, the diagram
shows the type and byte count if there is a diff. Otherwise it previews
both ends. Binary previews use hex. If only the string types differ, the
report shows both types and a note that the text matches.

Diffs compare the full values. An ellipsis marks omitted unchanged text
on a single line. Long multiline diffs show whole lines around each change.
Each `@@` header gives the starting line and line count on both sides.
Context stops at blank lines and can extend back to the start of a nearby
paragraph.

## Object lifetimes and allocations

Recording a value can keep it alive until the assertion finishes. For
example, suppose `wp` is a weak pointer to `obj`. In
`assert.OK(t, obj != nil && cleared(wp))`, a GC inside `cleared` can still
see the recorded reference to `obj`. With `defer assert.OK(...)`, recorded
values can stay live until the deferred call runs.

Instrumentation can also allocate memory. When testing garbage collection
or measuring allocations with `testing.AllocsPerRun`, keep assertions
outside the operation or closure being measured.
