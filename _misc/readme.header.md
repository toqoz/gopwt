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
