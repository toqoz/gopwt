#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go build -o "$tmp/gopwt" ./cmd/gopwt
go test -toolexec="$tmp/gopwt" ./_integrationtest/{dont_parse_testdata,t_run} \
    ./_integrationtest/regression/issue{33,40,44}

# Exercise vendoring without adding a vendor directory to the checkout.
root=$PWD
cp -R _integrationtest/regression/issue36 "$tmp/client"
cd "$tmp/client"
export GOWORK=off
go mod init example.com/issue36
go mod edit -require=github.com/toqoz/gopwt/v3@v3.0.0 -replace="github.com/toqoz/gopwt/v3=$root"
go mod edit -tool=github.com/toqoz/gopwt/v3/cmd/gopwt
go mod tidy
go mod vendor
go test -mod=vendor -toolexec="$tmp/gopwt" ./...
go tool gopwt test -mod=vendor -count=1 ./...

# The module's own tool should produce a power assertion without a PATH install.
cp -R "$root/_example" ./example
if go tool gopwt test -mod=vendor -run '^TestSum$' ./example > "$tmp/output"; then
    echo 'expected TestSum to fail' >&2
    exit 1
fi
grep -Fq '+++ [int] a+b' "$tmp/output" || { cat "$tmp/output" >&2; exit 1; }
