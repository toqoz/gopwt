# How gopwt chooses which values to record

gopwt prioritizes the behavior of the test, then the two values needed for
a comparison diff, then other intermediate values. If a capture would force
an evaluation order, gopwt tries to record several values together. If that
fails, it leaves a gap in the diagram. It never rereads a variable to fill
that gap on failure.

## A comparison with a message

Consider this assertion from [TestDiagrams](../cmd/gopwt/testdata/sample/plan_test.go).
Here `tt.in` is 21, `tt.want` is 73 and `double` returns twice its argument.

```go
assert.OK(t, tt.want == double(tt.in), fmt.Sprintf("row %d", tt.in))
```

Each arrow shows a required dependency in the original expression.
`double` must run before `fmt.Sprintf`. The read of `tt.want` can occur
before or after either call.

```mermaid
flowchart TD
    input["Read tt.in for double"] --> doubled["double(tt.in)"]
    doubled --> compare["Compare the integers"]
    want["Read tt.want"] --> compare
    doubled --> message["fmt.Sprintf(...)"]
    compare --> check["assert.OK(...)"]
    message --> check
```

Go [orders calls from left to right](https://go.dev/ref/spec#Order_of_evaluation).
Wrapping `tt.want` in a call to `Capture` would force the read to happen
before `double` and `fmt.Sprintf`. Reading it again on failure could report a
value changed by either call. Even constructing a message can run user code,
such as a `String` method.

Instead, the wrapper keeps the test handle, both operands and the message in
[one assignment](https://go.dev/ref/spec#Assignment_statements). The following is the
generated code with shorter local names and the original assertion text
stored in `source`.

```go
var r assert.Recorder
r.Start(source, "").Compare(16, "tt.want", 24, "double(tt.in)")
test, left, right, msg := t, tt.want,
    assert.Capture(&r, 24, double(assert.Capture(&r, 34, tt.in))),
    fmt.Sprintf("row %d", tt.in)
r.OK(test, assert.Capture(&r, 21, assert.Capture(&r, 16, left) == right), msg)
```

[`Capture`](../assert/capture.go) records a value and returns it unchanged.
The read of `tt.in` for `double` must already happen before the call, so it
can be recorded in place. The comparison uses the saved `left` and `right`.
The message still runs on a passing test.

The numeric arguments to `Compare` and `Capture` are byte offsets in the
original assertion. The [recorder](../assert/recorder.go) uses them to place
21 under the first `tt.in`, 42 under `double`, 73 under `tt.want` and
`false` under `==`. The left operand is the **got** side and the right is
**want**, regardless of the variable names.

Only formatting waits until failure. Reference values retain Go's usual
sharing semantics, so a recorded slice can show later changes to its elements.

Each function invocation reuses a local recorder for synchronous assertions.
`OK` and `Require` release recorded values as soon as the assertion
finishes, after reporting any failure. Waiting for the next assertion
would keep objects alive across a [garbage collection](../cmd/gopwt/testdata/sample/lifetime_test.go).
A `go` or `defer` statement gets its own recorder on every execution,
since its report may run after the next assertion.

## Where a value can be recorded

The [compiler wrapper](../cmd/gopwt/compile.go) type-checks the files Go
selected using the compiler's import configuration. It resolves direct
assertion calls and [local aliases](../cmd/gopwt/aliases.go) initialized
directly from `assert.OK` or `assert.Require`. It checks variable identity
across the file, including closures. Any reassignment or address-taking
disqualifies an alias, even if the write follows the assertion.

For each recognized assertion in a test file, the
[planner](../cmd/gopwt/plan.go) decides which values to observe. The
[emitter](../cmd/gopwt/expression.go) applies that plan to a
[temporary copy](../cmd/gopwt/rewrite.go) of the source.

The planner considers later calls, channel receives and logical operations
within the expression that consumes a value. The same read of `n` can
require different treatment depending on where the parentheses are.

| Expression | Decision |
| --- | --- |
| `id(n) == inc()` | Record `n` as an argument to `id`. If `inc` changes `n` from 0 to 1, the input to `id` was 0. A second read on failure would show 1. |
| `add(n, inc())` | Keep both arguments together. Go leaves the read of `n` relative to `inc()` unspecified. |
| `ready && check(x)` | Plan each operand separately. The right side records values only if it runs. The same rule applies to `\|\|`. |
| `n + next() == want` | For integers, bind `n`, `next()` and `want` together and add the saved values. |

### Integer expressions in comparisons

For `assert.OK(t, n+next() == want)`, the wrapper can extend the same
assignment used for a comparison with a message. Omitting recorder calls,
the evaluation looks like this.

```go
test, x, y, expected := t, n, next(), want
sum := x + y
assert.OK(test, sum == expected)
```

This lets Go choose when to read `n` relative to `next()`. The wrapper
can split nested integer operations if they cannot panic and their types
are independent of the surrounding expression. It retains calls, indexing
and conversions as units. For example, it keeps `n/next()` together because
the divisor might be zero.

### Comparisons with an interface

In `v == mk()` and `v != mk()`, suppose `v` is a struct and `mk` returns
`any`. If `mk` changes `v`, saving a struct and converting it to `any` later
can change which value the comparison sees. The wrapper keeps the conversion
in the same assignment as the call. With recorder calls omitted, it emits
the equivalent of

```go
var left any
test, left, right := t, v, mk()
assert.OK(test, left == right)
```

The destination is the interface type from the comparison. The same rule
applies to a value of a type parameter, even though its constraint is also
an interface. If the destination type is hidden at the call site, the
wrapper keeps the original comparison and can omit the left operand.
The [regression tests](../cmd/gopwt/testdata/sample/plan_test.go) compare
outcomes with plain Go because the read order can depend on build flags.

### Comparisons inside short-circuit expressions

In `assert.OK(t, ready && got == next())`, moving `next()` into an
assignment before the assertion would call it even if `ready` were false.
Wrapping `got` in a call would force the read before `next()`.

The [wrapper](../cmd/gopwt/logical.go) can bind both operands as arguments
to a function literal where the comparison already occurs. For integer
operands, the condition looks like this with shorter names and just the
captures for the two values.

```go
ready && func(left, right int) bool {
    return assert.Capture(&r, 22, left) == right
}(got, assert.Capture(&r, 29, next()))
```

Go still decides when to read `got` relative to `next()`. When `ready`
is false, Go skips the entire call. All original calls remain in the
caller, including a direct `recover()` in a deferred function. The function
body compares the saved values using the original Go operator.

The same rule applies to either operand of `&&` and `||`, including
nested conditions. It shares the integer and interface conversion rules
above. When a required type cannot be named in this scope, gopwt keeps
the original comparison with just the [safe captures](limitations.md#a-conditionally-evaluated-comparison-with-a-function-call).

### Which comparisons get a diff

gopwt recognizes `==`, `reflect.DeepEqual`, `slices.Equal`, `bytes.Equal` and
`maps.Equal` by operator or function identity. A method named `Equal` may
implement a different relation.

For a comparison inside `&&` or `||`, the recorder uses the original boolean
results to decide whether to print a diff. Both operands must be available,
the comparison must have run and failed, and no enclosing disjunction may
have succeeded. For example, in `(a == b || ready) && c == d`, if `ready`
rescues a failed `a == b`, only the failed `c == d` gets a diff. In
`a == b || c == d`, a failed assertion can show both diffs. The search
stops at negation, function arguments and other operators.

### Recording arguments together

In `first() + add(n, inc())`, moving the arguments of `add` to a preceding
statement would run `inc` before `first`. The wrapper can use Go's
[multiple-result call syntax](https://go.dev/ref/spec#Calls) at the original
call site. With recorder details omitted, the expression has this shape.

```go
first() + add(group(n, inc()))
```

The [helper generator](../cmd/gopwt/arguments.go) emits one private function
per required argument count in each temporary file. The helper receives
the arguments, records the ones still needed and returns them in order.
There is no fixed gopwt limit on argument count.

The helper's type arguments come from the callee's parameter types. This
preserves interface conversions and gives untyped constants their intended
types. If a type cannot be named at the call site, the planner skips grouping.
It also preserves `f(tag, xs...)` as a slice expansion. Passing a slice as
one result of a helper can silently turn it into a single element of
`...any`.

### Recording the condition as a whole

The [statement planner](../cmd/gopwt/comparison.go) can bind the complete
condition alongside the messages when splitting the comparison could move a
panic. For example, `a() == b()` can panic if both return interfaces holding
slices of the same type. Moving that comparison after `message()` would impose
an order. Similarly, recording `f()/g()` before a message could skip the
message on division by zero. The planner can still record the calls.

## Other reasons to keep an expression intact

| Case | What the wrapper preserves |
| --- | --- |
| `s.ready`, `arr[i]`, `&n` | Copying an addressable struct or array could read unrelated memory. Recording an address never requires dereferencing it. See the [race tests](../assert/concurrent_test.go). |
| `1 << shift`, named booleans, `nil` | The surrounding expression can supply a type. The planner keeps that context or supplies the resolved type explicitly. |
| `len(*p)` for a pointer to an array | A constant length can be known without evaluating `*p`. A capture must not introduce a dereference. |
| Floating-point `x*y + z` | Go permits a [fused operation](https://go.dev/ref/spec#Floating_point_operators). A separately rounded product might never feed the addition. The planner keeps the expression together. An explicit `float64(x*y)` in the source requires rounding. |
| `go`, `defer` and control statement headers | Arguments to `go` and `defer` stay in the caller. Headers use inline captures so a new function frame cannot interfere with a direct `recover()`. |

The [floating-point test](../cmd/gopwt/testdata/sample/plan_test.go) uses
`float64` inputs `x = 1 + 0x1p-27`, `y = 1 - 0x1p-27` and `z = -1`.
Fusing `x*y + z` gives `-0x1p-54`. Rounding the product first gives 1,
so the sum becomes 0. Recording the product could change which assertions
pass. The planner runs before optimization and keeps the expression intact
even on machines where the compiler emits separate instructions.

## Inspecting a rewrite

Start with the [examples of missing values and diffs](limitations.md).
If the report still looks unexpected, inspect the generated code.

Run these commands from the repository root. The first test fails on purpose.
`GOPWT_DEBUG` prints the temporary directories and keeps the rewritten files.
Look for `plan_test.go` and search for `tt.want`.

```sh
GOPWT_DEBUG=1 go tool gopwt test -a -count=1 -run '^TestDiagrams$' ./cmd/gopwt/testdata/sample
go test -count=1 -run '^(TestPlan|TestToolExec)$' ./cmd/gopwt
go tool gopwt test -race -count=1 ./assert
```

When changing a rule, add a case to [TestPlan](../cmd/gopwt/plan_test.go)
and exercise the generated code in the [sample tests](../cmd/gopwt/testdata/sample/plan_test.go).
[TestToolExec](../cmd/gopwt/main_test.go) compares observations from ordinary
and instrumented builds, including call traces and recovered panics. It
also checks the failure reports. A test can fail in both builds yet execute
different calls or display the wrong operands.

## Differential testing

From the repository root, run [difftest.py](../difftest.py) with Python 3.
It uses only the standard library. Each Linux job uses the workflow run
number as its seed. This gives every Go version the same cases and
preserves them on a rerun. Local runs default to seed 1.

Each seed exercises 189 fixed cases and, by default, 300 generated
cases. The script compares subtest results, call traces,
recorded state and recovered panics between `go test` and
`go tool gopwt test`. The generated assertions can fail on purpose.
The script succeeds only if the observations match and the instrumented
run produces diagrams.

```sh
python3 difftest.py
python3 difftest.py --seeds 1-20
python3 difftest.py --seed 7 -- -race
python3 difftest.py --seed 7 -- '-gcflags=all=-N -l'
```

To investigate a difference, rerun the same seed and flags with `--keep`
and inspect the file printed by the script. Use `--count 0` for just the
fixed cases. Keep the subtest helper when reducing a failure. An immediately
invoked closure can change the compiler's choice of when to copy a value.
For example, the interface comparison regression disappeared in that
layout. Add a small reproducer to the sample tests once you isolate a case.
