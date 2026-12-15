.DEFAULT_GOAL := test

TESTPKG = ./...
VERBOSE_FLAG = $(if $(VERBOSE),-v)

# lint
lint-deps:
	which golint || go get golang.org/x/lint/golint
lint: lint-deps
	go vet ./...
	rm -f .golint.txt
	golint ./... | grep -v 'internal.*exported\|translatedassert.*\(package comment\|exported\|underscores\)' | tee .golint.txt
	test ! -s .golint.txt

# test
test:
	go test $(VERBOSE_FLAG) $(TESTPKG)
test-integration: test
	./_integrationtest/test.sh

# run example
example:
	go build -o ./gopwt ./cmd/gopwt
	go test -toolexec="$(CURDIR)/gopwt" ./_example
# generate
gen-readme:
	_misc/gen-readme.bash
gen-op:
	_misc/gen-op.bash
gen: gen-op gen-readme
