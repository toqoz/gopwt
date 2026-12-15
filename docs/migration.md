# Migrating from `gopwt.Empower`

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
remove only the call to `gopwt.Empower()`. Remove the root
`github.com/ToQoz/gopwt` import. Keep `github.com/ToQoz/gopwt/assert`.

## Update the module

Follow the [setup instructions](../README.md#getting-started) to register
the wrapper in `go.mod`. You can skip adding the sample test. Run
`go mod tidy` and commit the changes to `go.mod` and `go.sum` so that CI
and other developers use the same revision.

When upgrading from `v2.1.0+incompatible`, Go may print `downgraded`.
That tag predates `go.mod`. Go assigns the new revision a `v1.3.1-0.…`
pseudo-version on the existing module path. Check `go.mod` for the
`tool github.com/ToQoz/gopwt/cmd/gopwt` line.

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
