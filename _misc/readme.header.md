# gopwt

Power assertions for Go. Write an ordinary Go expression and see the values
that led to a failure, including calls, arithmetic and comparisons.

[Migration guide for existing projects](docs/migration.md)

## Getting started

Use Go 1.25 or later. From your module, register the compiler wrapper in
`go.mod`. The `v2.1.0` release predates the wrapper. This command pins the
wrapper and assertion library to the same revision.

```sh
go get -tool github.com/ToQoz/gopwt/cmd/gopwt@0d00c3e7a927
```

Add this test to `main_test.go`, adjusting the package name if needed.

```go
package example

import (
	"testing"

	"github.com/ToQoz/gopwt/assert"
)
