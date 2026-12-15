#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go build -o "$tmp/gopwt" ./cmd/gopwt
if go test -toolexec="$tmp/gopwt" -run '^TestSum$' ./_example > "$tmp/output"; then
    echo 'expected TestSum to fail' >&2
    exit 1
fi
grep -q '^    main_test.go:.*\[FAIL Assertion\]' "$tmp/output"
{
    cat _misc/readme.header.md
    echo
    sed -n '/^func TestSum(/,/^}/p' _example/main_test.go
    echo '```'
    echo
    echo 'Run `go test -toolexec=gopwt ./...`. The example produces this diagnostic.'
    echo
    echo '```text'
    sed -n '/^    main_test.go:/,/^FAIL$/{ /^FAIL$/!p; }' "$tmp/output"
    echo '```'
    cat _misc/readme.footer.md
} > README.md
