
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
go install github.com/ToQoz/gopwt/cmd/gopwt
gopwt test ./...
go test -toolexec=gopwt ./...
```

Plain `go test` still checks every assertion. It reports the caller and
messages without intermediate values. To enable the installed wrapper in
a project shell, add `-toolexec=gopwt` to `GOFLAGS`. This also applies to
other Go commands that accept the flag.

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
For `s.field` and `array[i]`, gopwt does not copy the entire addressable
struct or array. For `&x`, it records the address without reading `x`.

Go [leaves the order of some reads unspecified](https://go.dev/ref/spec#Order_of_evaluation).
In `n == inc()-1`, if `inc` modifies `n`, recording `n` first could change the
test result. gopwt skips reads like these, so the diagram may omit a value
and the comparison may have no diff. Use separate statements to specify
the order and see both values.

```go
before := n
after := inc()
assert.OK(t, before == after-1)
```

If the wrapper cannot parse or type-check a package, the original sources
go to the compiler. An incompatible wrapper or assertion library produces
a warning. If generated code fails to compile, gopwt warns and retries
with the original sources. The original assertions still run.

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
