# Migrating to gopwt v3

Keep your `assert.OK` and `assert.Require` calls, including their messages.
Use `go tool gopwt test` to enable power assertions. The wrapper requires
Go 1.25 or later and a Go module.

## Remove the old launcher

Delete `TestMain` if its only job was to start gopwt. For example, remove
this entire function along with the imports it leaves unused.

```go
func TestMain(m *testing.M) {
	flag.Parse()
	gopwt.Empower()
	os.Exit(m.Run())
}
```

If `TestMain` also sets up fixtures or cleans up resources, keep it and
remove only the call to `gopwt.Empower()` and the old root package import.

## Update imports and dependencies

Change the assertion import in your test files. Keep any import aliases.
Use lowercase `toqoz` even if the old import used mixed case.

```diff
- "github.com/toqoz/gopwt/assert"
+ "github.com/toqoz/gopwt/v3/assert"
```

If you tried an earlier wrapper, check the `tool` entry in `go.mod`.
If its path differs from `github.com/toqoz/gopwt/v3/cmd/gopwt`, remove
the old entry first. For `go mod edit -droptool=...`, copy the exact
path from `go.mod`, including capitalization.

Register the v3 wrapper and update your module dependencies.

```sh
go get -tool github.com/toqoz/gopwt/v3/cmd/gopwt
go mod tidy
```

Commit `go.mod` and `go.sum`. Go tracks v3 separately from the older
module path, so a dependency can still use the earlier release.

## Update test commands

For power assertions, run this from the module directory.

```sh
go tool gopwt test ./...
```

Keep your existing Go test flags, such as `-race`, `-cover` and `-run`.
You can also [pass `-toolexec` directly to `go test`](../README.md#running-tests).

| Old setting | What to change |
| --- | --- |
| `GOPWT_OFF=1` | Run plain `go test ./...`. If you set `-toolexec` in `GOFLAGS`, remove it there too. |
| `-testdata testdata,migrations` | Drop the flag. Tests run in the package directory and can read these directories directly. |
| `GOPWT_DEBUG=1` | Keep it to retain temporary instrumented files. The wrapper prints their location when it compiles them. |

To check the migration, run a failing assertion with and without the
wrapper. Both runs should fail. The run with the wrapper also shows the
values of the evaluated expressions.
