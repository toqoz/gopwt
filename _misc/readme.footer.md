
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
