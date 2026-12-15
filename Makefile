.DEFAULT_GOAL := test

TESTPKG = ./...
VERBOSE_FLAG = $(if $(VERBOSE),-v)

.PHONY: lint test test-integration example gen-readme gen

lint:
	go vet ./...
	@files=$$(gofmt -l doc.go assert cmd _example) && test -z "$$files" || { echo "$$files"; exit 1; }

# test
test:
	go test $(VERBOSE_FLAG) $(TESTPKG)
test-integration: test
	./_integrationtest/test.sh

# run example
example:
	go tool gopwt test ./_example
# generate
gen-readme:
	_misc/gen-readme.bash
gen: gen-readme
