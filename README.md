# gopwt

Power assertions for Go. Write an ordinary Go expression and see the values
that led to a failure, including calls, arithmetic and comparisons.

[Migration guide for existing projects](docs/migration.md)

## Getting started

Use Go 1.25 or later. From your module, register the compiler wrapper in
`go.mod`. The wrapper and assertion library share the same module version.

```sh
go get -tool github.com/toqoz/gopwt/v3/cmd/gopwt
```

Add this test to `main_test.go`, adjusting the package name if needed.

```go
package example

import (
	"testing"

	"github.com/toqoz/gopwt/v3/assert"
)

func TestSum(t *testing.T) {
	a, b, want := 1, 3, 5
	assert.OK(t, a+b == want, "total price")
}
```

Run the test with the tool registered in `go.mod`. The example fails on purpose.

```sh
go mod tidy
go tool gopwt test ./...
```

```text
assert.OK(t, a+b == want, "total price")
             ||| |  |
             ||| |  5
             ||| false
             ||3
             |4
             1
Assertion messages:
    - total price
--- [int] want
+++ [int] a+b
@@ -1,1 +1,1 @@
-5
+4
```

`assert.OK` reports a failure and continues. `assert.Require` reports the
failure and skips the rest of the test. Both accept optional messages.

## Examples

Expand a test to see its code and output from the [example suite](_example/main_test.go).
Pointer and channel addresses are abbreviated for readability.

<details>
<summary>String and multiline diffs</summary>

```go
func TestStringDiff(t *testing.T) {
	assert.OK(t, "supersoper" == "supersuper")

	expected := `foo
baz
bar2
bar`
	got := `foo
baz
bar
bar`
	assert.OK(t, got == expected)

	expected = `<div>
<div>
foo
</div>
</div>`
	got = `<div>
bar
</div>`
	assert.OK(t, got == expected)
}
```

```text
    main_test.go:67: [FAIL Assertion]
        assert.OK(t, "supersoper" == "supersuper")
                                  |
                                  false
        --- [string] "supersuper"
        +++ [string] "supersoper"
        @@ -1,1 +1,1 @@
        supers[-u-]{+o+}per
    main_test.go:77: [FAIL Assertion]
        assert.OK(t, got == expected)
                     |   |  |
                     |   |  "foo
                     |   |  baz
                     |   |  bar2
                     |   |  bar"
                     |   false
                     "foo
                     baz
                     bar
                     bar"
        --- [string] expected
        +++ [string] got
        @@ -1,4 +1,4 @@
        foo
        baz
        bar[-2-]
        bar
    main_test.go:87: [FAIL Assertion]
        assert.OK(t, got == expected)
                     |   |  |
                     |   |  "<div>
                     |   |  <div>
                     |   |  foo
                     |   |  </div>
                     |   |  </div>"
                     |   false
                     "<div>
                     bar
                     </div>"
        --- [string] expected
        +++ [string] got
        @@ -1,5 +1,3 @@
         <div>
        -<div>
        -foo
        -</div>
        +bar
         </div>
```

</details>

<details>
<summary>Nested function calls</summary>

```go
func TestNestedCallExpr(t *testing.T) {
	rev := func(a bool) bool {
		return !a
	}

	assert.OK(t, rev(rev(rev(true))))
}
```

```text
    main_test.go:118: [FAIL Assertion]
        assert.OK(t, rev(rev(rev(true))))
                     |   |   |   |
                     |   |   |   true
                     |   |   false
                     |   true
                     false
```

</details>

<details>
<summary>Calls with side effects</summary>

```go
func TestCallWithNonIdempotentFunc(t *testing.T) {
	i := 0
	incl := func() int {
		i++
		return i
	}

	assert.OK(t, incl()+incl() == incl()+incl())
	assert.OK(t, incl() == incl())
	assert.OK(t, incl() == incl())
	assert.OK(t, incl() == incl())
	assert.OK(t, incl() == incl())
	assert.OK(t, (incl() == incl()) != (incl() == incl()))

	i2 := 0
	incl2 := func(i3 int) int {
		i2 += i3
		return i2
	}

	assert.OK(t, incl2(incl2(2)) == 10)
}
```

```text
    main_test.go:128: [FAIL Assertion]
        assert.OK(t, incl()+incl() == incl()+incl())
                     |     ||      |  |     ||
                     |     ||      |  |     |4
                     |     ||      |  |     7
                     |     ||      |  3
                     |     ||      false
                     |     |2
                     |     3
                     1
        --- [int] incl()+incl()
        +++ [int] incl()+incl()
        @@ -1,1 +1,1 @@
        -7
        +3
    main_test.go:129: [FAIL Assertion]
        assert.OK(t, incl() == incl())
                     |      |  |
                     |      |  6
                     |      false
                     5
        --- [int] incl()
        +++ [int] incl()
        @@ -1,1 +1,1 @@
        -6
        +5
    main_test.go:130: [FAIL Assertion]
        assert.OK(t, incl() == incl())
                     |      |  |
                     |      |  8
                     |      false
                     7
        --- [int] incl()
        +++ [int] incl()
        @@ -1,1 +1,1 @@
        -8
        +7
    main_test.go:131: [FAIL Assertion]
        assert.OK(t, incl() == incl())
                     |      |  |
                     |      |  10
                     |      false
                     9
        --- [int] incl()
        +++ [int] incl()
        @@ -1,1 +1,1 @@
        -10
        +9
    main_test.go:132: [FAIL Assertion]
        assert.OK(t, incl() == incl())
                     |      |  |
                     |      |  12
                     |      false
                     11
        --- [int] incl()
        +++ [int] incl()
        @@ -1,1 +1,1 @@
        -12
        +11
    main_test.go:133: [FAIL Assertion]
        assert.OK(t, (incl() == incl()) != (incl() == incl()))
                      |      |  |       |   |      |  |
                      |      |  |       |   |      |  16
                      |      |  |       |   |      false
                      |      |  |       |   15
                      |      |  |       false
                      |      |  14
                      |      false
                      13
    main_test.go:141: [FAIL Assertion]
        assert.OK(t, incl2(incl2(2)) == 10)
                     |     |         |
                     |     |         false
                     |     2
                     4
        --- [int] 10
        +++ [int] incl2(incl2(2))
        @@ -1,1 +1,1 @@
        -10
        +4
```

</details>

<details>
<summary>Struct fields</summary>

```go
func TestSelectorExpr(t *testing.T) {
	type user struct{ name string }
	u := user{"gopwt"}
	assert.OK(t, u.name == "no-name")
}
```

```text
    main_test.go:151: [FAIL Assertion]
        assert.OK(t, u.name == "no-name")
                       |    |
                       |    false
                       "gopwt"
        --- [string] "no-name"
        +++ [string] u.name
        @@ -1,1 +1,1 @@
        -no-name
        +gopwt
```

</details>

<details>
<summary>Comparing structs with reflect.DeepEqual</summary>

```go
func TestStructType(t *testing.T) {
	foox := "foo------x"
	assert.OK(t, reflect.DeepEqual(struct{ Name string }{foox}, struct{ Name string }{"foo"}))
	assert.OK(t, reflect.DeepEqual(struct{ Name string }{Name: foox}, struct{ Name string }{Name: "foo"}))
}
```

```text
    main_test.go:109: [FAIL Assertion]
        assert.OK(t, reflect.DeepEqual(struct{ Name string }{foox}, struct{ Name string }{"foo"}))
                     |                 |                     |      |
                     |                 |                     |      struct { Name string }{Name:"foo"}
                     |                 |                     "foo------x"
                     |                 struct { Name string }{Name:"foo------x"}
                     false
        --- [struct { Name string }] struct{ Name string }{"foo"}
        +++ [struct { Name string }] struct{ Name string }{foox}
        @@ -1,3 +1,3 @@
        struct { Name string }{
          Name: "foo{+------x+}",
        }
    main_test.go:110: [FAIL Assertion]
        assert.OK(t, reflect.DeepEqual(struct{ Name string }{Name: foox}, struct{ Name string }{Name: "foo"}))
                     |                 |                           |      |
                     |                 |                           |      struct { Name string }{Name:"foo"}
                     |                 |                           "foo------x"
                     |                 struct { Name string }{Name:"foo------x"}
                     false
        --- [struct { Name string }] struct{ Name string }{Name: "foo"}
        +++ [struct { Name string }] struct{ Name string }{Name: foox}
        @@ -1,3 +1,3 @@
        struct { Name string }{
          Name: "foo{+------x+}",
        }
```

</details>

<details>
<summary>Map keys and values</summary>

```go
func TestMapType(t *testing.T) {
	k := "b--------key"
	v := "b------value"
	assert.OK(t, reflect.DeepEqual(map[string]string{}, map[string]string{
		"a": "a",
		k:   v,
	}))
}
```

```text
    main_test.go:93: [FAIL Assertion]
        assert.OK(t, reflect.DeepEqual(map[string]string{}, map[string]string{
                     |                 |                    |
                     |                 |                    map[string]string{"a":"a", "b--------key":"b------value"}
                     |                 map[string]string{}
                     false
                "a": "a",
                k:   v,
                |    |
                |    "b------value"
                "b--------key"
            }))
        --- [map[string]string] map[string]string{\n        "a": "a",\n        k:   v,\n    }
        +++ [map[string]string] map[string]string{}
        @@ -1,4 +1,1 @@
        -map[string]string{
        -  "a":            "a",
        -  "b--------key": "b------value",
        -}
        +map[string]string{}
```

</details>

<details>
<summary>Slice indexing</summary>

```go
func TestArrayType(t *testing.T) {
	index := 1
	assert.OK(t, []int{
		1,
		2,
	}[index] == 3)
}
```

```text
    main_test.go:101: [FAIL Assertion]
        assert.OK(t, []int{
                     |
                     []int{1, 2}
                1,
                2,
            }[index] == 3)
             ||      |
             ||      false
             |1
             2
        --- [int] 3
        +++ [int] []int{\n        1,\n        2,\n    }[index]
        @@ -1,1 +1,1 @@
        -3
        +2
```

</details>

<details>
<summary>Unary operators, pointers and channel receives</summary>

```go
func TestUnaryExpr(t *testing.T) {
	assert.OK(t, +1 == -1)

	a := "a"
	b := "a"
	assert.OK(t, &a == &b)

	wg := sync.WaitGroup{}
	ch := make(chan int)

	wg.Add(1)
	go func() {
		assert.OK(t, <-ch == 0)
		wg.Done()
	}()
	ch <- 1
	wg.Wait()
	close(ch)
}
```

```text
    main_test.go:47: [FAIL Assertion]
        assert.OK(t, +1 == -1)
                     |  |  |
                     |  |  -1
                     |  false
                     1
        --- [int] -1
        +++ [int] +1
        @@ -1,1 +1,1 @@
        --1
        +1
    main_test.go:51: [FAIL Assertion]
        assert.OK(t, &a == &b)
                     |  |  |
                     |  |  (*string)(0x1)
                     |  false
                     (*string)(0x2)
        --- [*string] &b
        +++ [*string] &a
        @@ -1,1 +1,1 @@
        -(*string)(0x1)
        +(*string)(0x2)
    main_test.go:58: [FAIL Assertion]
        assert.OK(t, <-ch == 0)
                     | |  |
                     | |  false
                     | (chan int)(0x3)
                     1
        --- [int] 0
        +++ [int] <-ch
        @@ -1,1 +1,1 @@
        -0
        +1
```

</details>

<details>
<summary>Literals and arithmetic</summary>

```go
func TestBasicLit(t *testing.T) {
	assert.OK(t, "a" == "b")
	assert.OK(t, 1 == 2)

	a := 1
	b := 2
	c := 3
	assert.OK(t, a+c == b)
	assert.OK(t, (a+c)+a == b)
	assert.OK(t, `foo
bar` == "bar")
}
```

```text
    main_test.go:34: [FAIL Assertion]
        assert.OK(t, "a" == "b")
                         |
                         false
        --- [string] "b"
        +++ [string] "a"
        @@ -1,1 +1,1 @@
        -b
        +a
    main_test.go:35: [FAIL Assertion]
        assert.OK(t, 1 == 2)
                       |
                       false
        --- [int] 2
        +++ [int] 1
        @@ -1,1 +1,1 @@
        -2
        +1
    main_test.go:40: [FAIL Assertion]
        assert.OK(t, a+c == b)
                     ||| |  |
                     ||| |  2
                     ||| false
                     ||3
                     |4
                     1
        --- [int] b
        +++ [int] a+c
        @@ -1,1 +1,1 @@
        -2
        +4
    main_test.go:41: [FAIL Assertion]
        assert.OK(t, (a+c)+a == b)
                      ||| || |  |
                      ||| || |  2
                      ||| || false
                      ||| |1
                      ||| 5
                      ||3
                      |4
                      1
        --- [int] b
        +++ [int] (a+c)+a
        @@ -1,1 +1,1 @@
        -2
        +5
    main_test.go:42: [FAIL Assertion]
        assert.OK(t, `foo
                     |
                     "foo
                     bar"
        bar` == "bar")
             |
             false
        --- [string] "bar"
        +++ [string] `foo\nbar`
        @@ -1,1 +1,2 @@
        +foo
         bar
```

</details>

<details>
<summary>Package variables and errors</summary>

```go
func TestPkgValue(t *testing.T) {
	assert.OK(t, sql.ErrNoRows == fmt.Errorf("error"))
}
```

```text
    main_test.go:145: [FAIL Assertion]
        assert.OK(t, sql.ErrNoRows == fmt.Errorf("error"))
                         |         |  |
                         |         |  *errors.errorString: error
                         |         false
                         *errors.errorString: sql: no rows in result set
        --- [*errors.errorString] fmt.Errorf("error")
        +++ [*errors.errorString] sql.ErrNoRows
        @@ -1,1 +1,1 @@
        -error
        +sql: no rows in result set
```

</details>

<details>
<summary>Custom failure messages</summary>

```go
func TestWithMessage(t *testing.T) {
	var receiver *struct{}
	receiver = nil
	assert.OK(t, receiver != nil, "receiver should not be nil")
}
```

```text
    main_test.go:21: [FAIL Assertion]
        assert.OK(t, receiver != nil, "receiver should not be nil")
                     |        |  |
                     |        |  <nil>
                     |        false
                     (*struct {})(nil)
        Assertion messages:
            - receiver should not be nil
```

</details>

<details>
<summary>Subtests with t.Run</summary>

```go
func TestWithTestingRun(t *testing.T) {
	t.Run("A", func(t *testing.T) {
		assert.OK(t, 1 == 2)
	})
	t.Run("B", func(t *testing.T) {
		assert.OK(t, 3 == 4)
	})
}
```

```text
    --- FAIL: TestWithTestingRun/A
        main_test.go:26: [FAIL Assertion]
            assert.OK(t, 1 == 2)
                           |
                           false
            --- [int] 2
            +++ [int] 1
            @@ -1,1 +1,1 @@
            -2
            +1
    --- FAIL: TestWithTestingRun/B
        main_test.go:29: [FAIL Assertion]
            assert.OK(t, 3 == 4)
                           |
                           false
            --- [int] 4
            +++ [int] 3
            @@ -1,1 +1,1 @@
            -4
            +3
```

</details>

## Running tests

`go tool gopwt test` runs `go test` with the module's own gopwt binary as
the compiler wrapper. It forwards your test arguments and returns the exit
status of `go test`. No global installation is needed.

```sh
go tool gopwt test ./...
go tool gopwt test -race -cover -run TestSum ./...
```

You can also pass the wrapper directly to `go test`. To use the binary
selected by `go.mod` in a shell, run the following command.

```sh
go test -toolexec="$(go tool -n gopwt)" ./...
```

If you prefer an installed binary on your `PATH`, install it from your
module. Reinstall it when you update gopwt or change Go toolchains.

```sh
go install github.com/toqoz/gopwt/v3/cmd/gopwt
gopwt test ./...
go test -toolexec=gopwt ./...
```

Plain `go test` still checks every assertion. It reports the caller and
messages without intermediate values. To enable the installed wrapper in
a project shell, add `-toolexec=gopwt` to `GOFLAGS`. This also applies to
other Go commands that accept the flag.

### Editors

If `gopwt` is on your editor's `PATH`, add `-toolexec=gopwt` to its test flags.

To use the version in `go.mod` with VS Code on macOS or Linux, open the module
root as your workspace. Save [this wrapper](https://gist.github.com/toqoz/b8eab4e67db77168cc7811ccda84e044)
as `bin/gopwt`, run `chmod +x bin/gopwt`, and add this to `.vscode/settings.json`.

```json
{
  "go.testFlags": ["-toolexec=\"${workspaceFolder}/bin/gopwt\""]
}
```

The wrapper resolves the tool path each time because `go.testFlags` doesn't
expand `$(...)` and Go can evict cached binaries.

## How it works

The Go command selects packages, build constraints, and compiler flags.
The wrapper reads the compiler's import configuration to resolve calls to
this package, including aliases and dot imports. It gives the compiler
temporary copies of just the changed test files. Your checkout is unchanged.
The first build with a new wrapper can take longer because it uses a
separate compiler cache key.

See [how gopwt chooses which values to record](docs/instrumentation.md)
for a worked example, an evaluation order diagram and the generated Go code.

Each assertion records values as Go evaluates the expression. A skipped
operand of `&&` or `||` produces no record. Values are formatted only on
failure. Pointers, slices and maps keep their ordinary Go reference semantics.

Use `assert.OK` or `assert.Require` directly in `*_test.go` files, including
in `go`, `defer` and control statement headers. Where you put the comparison
determines what gopwt can show.

| Failing assertion | Report for `got, want := 3, 5` |
| --- | --- |
| `assert.OK(t, got == want)` | Both values and a diff |
| `ok := got == want` followed by `assert.OK(t, ok)` | Only the value of `ok` (`false`) |
| `check := assert.OK` followed by `check(t, got == want)` | Both values and a diff if the local variable is never reassigned and its address is never taken |
| `assert.OK(t, ready && got == want)` | A diff when `ready` is true. Otherwise Go skips the comparison. |
| `assert.OK(t, ready && got == next())` with `next` returning 2 | When `ready` is true, a diff between 3 and 2. Otherwise `next()` never runs. |

gopwt shows diffs for `==`, `reflect.DeepEqual`, `slices.Equal`, `bytes.Equal`
and `maps.Equal` when it captures both operands. With `&&` and `||`, only
failed comparisons that contribute to the failure get a diff.

For `err == nil`, the diagram shows the concrete error type and message
without a redundant diff against nil. On failure, gopwt calls `Error()`
once per captured error, reusing the message for repeated pointers.
It skips typed nil receivers and catches panics from `Error()`. If two
messages match or one operand is a constant, the diff compares the
underlying values.

See [examples of missing values and diffs](docs/limitations.md) for other
cases and ways to get more detail.

Some operands stay in their original context to preserve typing and addressability.
For `s.field` and `array[i]`, gopwt does not copy the entire addressable
struct or array. For `&x`, it records the address without reading `x`.

Go [leaves the order of some reads unspecified](https://go.dev/ref/spec#Order_of_evaluation).
For example, in `assert.OK(t, got == double(x), message())`, recording `got`
first would force it to be read before both calls. Where possible, gopwt
binds the operands and messages in one assignment and compares the saved
values. It never evaluates the expression again to fill in a missing value.

Inside a call such as `add(n, next())`, gopwt can record arguments together
using a private helper generated for that argument count. Slice expansion
(`args...`) stays in the original call. Short-circuited operands stay on
their original paths.

Some diagrams omit values or a diff when splitting an expression could
change its behavior. For example, floating-point `x*y + z` may use a fused
instruction. gopwt shows the result of the whole expression without
introducing a separate rounded product. For code that depends on a particular
read order, use separate statements to make it explicit.

```go
before := n
after := inc()
assert.OK(t, before == after-1)
```

If parsing or type checking fails, gopwt passes the original sources to
the compiler. It also warns and skips instrumentation when the wrapper and
compiler use different Go minor versions. If generated code fails to
compile, gopwt warns and retries with the original sources.

Set `GOPWT_DEBUG=1` to see why analysis skipped a package and keep
temporary sources for inspection. Use `go tool gopwt test -a` to force
recompilation if needed.

## Developing

```sh
go tool gopwt test ./...
make test-integration
make gen-readme
```

`make gen-readme` runs the intentionally failing tests in [the example
package](_example) to regenerate the examples and their output.
