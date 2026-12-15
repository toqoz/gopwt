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
