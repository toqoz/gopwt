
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
