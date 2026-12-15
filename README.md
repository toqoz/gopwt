# gopwt

Power assertions for Go. Write an ordinary Go expression and see the values
that led to a failure, including calls, arithmetic and comparisons.

## Getting started

Use Go 1.25 or later. From your module, install the assertion package and
the compiler wrapper at the same revision. The older v2.1.0 tag predates the
wrapper, so select the branch explicitly.

```sh
go get github.com/ToQoz/gopwt/assert@master
go install github.com/ToQoz/gopwt/cmd/gopwt
```

Put the installed `gopwt` binary on your `PATH`. Use the same Go toolchain
for installation and testing so the wrapper can read compiler export data.
Add a test in a `*_test.go` file.

```go
package example

import (
	"testing"

	"github.com/ToQoz/gopwt/assert"
)

func TestSum(t *testing.T) {
	a, b, want := 1, 3, 5
	assert.OK(t, a+b == want, "total price")
}
```

Run `go test -toolexec=gopwt ./...`. The example produces this diagnostic.

```text
    main_test.go:15: [FAIL Assertion]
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
        @@ -1,1 +1,1@@
        -5
        +4
```

`assert.OK` reports a failure and continues. `assert.Require` reports the
failure and skips the rest of the test. Both accept optional messages.
See [more examples](_example/main_test.go) for strings, channels, structs
and nested calls.

## Running tests

```sh
go test -toolexec=gopwt ./...
go test -toolexec=gopwt -race -cover -run TestSum ./...
```

Plain `go test` still checks every assertion. It reports the caller and
messages without intermediate values. To enable the wrapper in a project
shell, add `-toolexec=gopwt` to `GOFLAGS`. This also applies to other Go
commands that accept the flag.

To migrate, remove `gopwt.Empower()` and the root `gopwt` import. Delete
`TestMain` if it only launched gopwt. Keep any setup specific to your tests.
Drop `-testdata` and `GOPWT_OFF`. Tests run in their usual package directory
and use ordinary Go test data. Omit `-toolexec` to disable instrumentation.

## How it works

The Go command selects packages, build constraints, and compiler flags.
The wrapper reads the compiler's import configuration to resolve calls to
this package, including aliases and dot imports. It gives the compiler
temporary copies of just the changed test files. Your checkout is unchanged.
The first build with a new wrapper can take longer because it uses a
separate compiler cache key.

Each assertion records values as Go evaluates the expression. A skipped
operand of `&&` or `||` produces no record. Values are formatted only on
failure. Pointers, slices and maps keep their ordinary Go reference semantics.

Instrumentation covers direct `assert.OK` and `assert.Require` statements in
`*_test.go`, including `go`, `defer` and control statement headers.
Calls through function variables keep plain diagnostics. Some operands
stay in their original context to preserve typing and addressability.
If the wrapper cannot parse or type-check a package, the original sources
go to the compiler for normal diagnostics.

Set `GOPWT_DEBUG=1` to keep the temporary sources and print their location
when the compiler runs. Use `go test -a` to force a rebuild if needed.

## Developing

```sh
go build -o ./gopwt ./cmd/gopwt
go test -toolexec="$PWD/gopwt" ./...
make test-integration
```

The tests in [the example package](_example) intentionally fail to show
the diagnostics.
