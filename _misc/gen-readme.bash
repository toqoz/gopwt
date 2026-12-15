#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go build -o "$tmp/gopwt" ./cmd/gopwt
if go test -count=1 -toolexec="$tmp/gopwt" ./_example > "$tmp/output"; then
    echo 'expected the example tests to fail' >&2
    exit 1
fi

# Keep subtests with the parent, and give each address a stable identifier.
diagnostic() {
    awk -v test="$1" '
        /^--- FAIL: / { show = ($3 == test); next }
        /^FAIL$/ { exit }
        show {
            if (/\[FAIL Assertion\]/) found = 1
            if (/^    --- FAIL: /) sub(/ \([0-9.]+s\)$/, "")
            if (match($0, /0x[0-9a-f]+\)/)) {
                addr = substr($0, RSTART, RLENGTH-1)
                if (!(addr in ids)) ids[addr] = ++n
                sub(/0x[0-9a-f]+\)/, "0x" ids[addr] ")")
            }
            gsub(/\t/, "    ")
            print
        }
        END { if (!found) exit 1 }
    ' "$tmp/output"
}

example() {
    echo
    echo '<details>'
    echo "<summary>$2</summary>"
    echo
    echo '```go'
    sed -n "/^func $1(/,/^}/p" _example/main_test.go
    echo '```'
    echo
    echo '```text'
    diagnostic "$1"
    echo '```'
    echo
    echo '</details>'
}

{
    cat _misc/readme.header.md
    echo
    sed -n '/^func TestSum(/,/^}/p' _example/main_test.go
    cat <<'EOF'
```

Run the test with the wrapper. The example fails on purpose.

```sh
go mod tidy
go test -toolexec="$(go tool -n gopwt)" ./...
```

```text
EOF
    # Omit the file location, which depends on where the example is pasted.
    diagnostic TestSum | sed '1d; s/^        //'
    cat <<'EOF'
```

`assert.OK` reports a failure and continues. `assert.Require` reports the
failure and skips the rest of the test. Both accept optional messages.

## Examples

Expand a test to see its code and output from the [example suite](_example/main_test.go).
Pointer and channel addresses are abbreviated for readability.
EOF
    example TestStringDiff 'String and multiline diffs'
    example TestNestedCallExpr 'Nested function calls'
    example TestCallWithNonIdempotentFunc 'Calls with side effects'
    example TestSelectorExpr 'Struct fields'
    example TestStructType 'Comparing structs with reflect.DeepEqual'
    example TestMapType 'Map keys and values'
    example TestArrayType 'Slice indexing'
    example TestUnaryExpr 'Unary operators, pointers and channel receives'
    example TestBasicLit 'Literals and arithmetic'
    example TestPkgValue 'Package variables and errors'
    example TestWithMessage 'Custom failure messages'
    example TestWithTestingRun 'Subtests with t.Run'
    cat _misc/readme.footer.md
} > "$tmp/README.md"
cp "$tmp/README.md" README.md
