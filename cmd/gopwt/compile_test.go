package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstrument(t *testing.T) {
	if testing.Short() {
		t.Skip("reads compiler export data")
	}
	t.Setenv("GOFLAGS", "")
	// Build the same import configuration the compiler sees, including
	// exact package versions and the current toolchain's export format.
	cfg, err := exec.Command("go", "list", "-export", "-f", "packagefile {{.ImportPath}}={{.Export}}",
		assertPath, "testing", "fmt", "reflect").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, cfg)
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "importcfg")
	if err := os.WriteFile(config, cfg, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-p", "sample", "-importcfg", config, "testdata/sample/sample.go", "testdata/sample/sample_test.go"}
	files, err := instrument(args)
	if err != nil || len(files) != 1 {
		t.Fatalf("got %d replacements, err=%v", len(files), err)
	}
	src := files[len(args)-1]
	if _, err := parser.ParseFile(token.NewFileSet(), "sample_test.go", src, 0); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"go __gopwt_.Start(", "defer __gopwt_.Start(", "check.Capture[count]", "check.CaptureAddress("} {
		if !bytes.Contains(src, []byte(s)) {
			t.Errorf("missing %q in generated source", s)
		}
	}

	otherVersion := append([]string{"-goversion", "go1.23.0"}, args...)
	if files, err := instrument(otherVersion); err == nil || len(files) != 0 || !strings.Contains(err.Error(), "go1.23.0") {
		t.Fatalf("expected a toolchain mismatch, got %v", err)
	}

	bom := filepath.Join(dir, "bom_test.go")
	in := "\xef\xbb\xbfpackage sample\nimport (\"testing\"; \"github.com/toqoz/gopwt/v3/assert\")\nfunc TestBOM(t *testing.T) { assert.OK(t, 1 == 2) }\n"
	if err := os.WriteFile(bom, []byte(in), 0600); err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = bom
	rewritten, err := instrument(args)
	if err != nil || len(rewritten) != 1 {
		t.Fatalf("instrumenting BOM file: %v", err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), bom, rewritten[len(args)-1], 0); err != nil {
		t.Fatal(err)
	}

	// Thousands of address-taken recorders in one frame can make the
	// compiler's stack maps grow quadratically. Keep one per invocation,
	// with separate storage for each delayed assertion.
	many := filepath.Join(dir, "many_test.go")
	in = `package sample
import ("testing"; "github.com/toqoz/gopwt/v3/assert")
func TestMany(t *testing.T) {
	` + strings.Repeat("assert.OK(t, true)\n", 100) + `
	if assert.OK(t, true); true {}
	func() { assert.OK(t, true) }()
	defer assert.OK(t, true)
	go assert.OK(t, true)
}`
	if err := os.WriteFile(many, []byte(in), 0600); err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = many
	repeated, err := instrument(args)
	if err != nil {
		t.Fatal(err)
	}
	generated := string(repeated[len(args)-1])
	if n, calls := strings.Count(generated, "assert.Recorder"), strings.Count(generated, ".Start("); n != 4 || calls != 104 {
		t.Errorf("generated %d recorders and %d calls, want 4 and 104", n, calls)
	}

	// Let the compiler report syntax and type errors against original files.
	bad := filepath.Join(dir, "bad_test.go")
	args[len(args)-1] = bad
	for _, in := range []string{"package sample\nfunc (", "package sample\nvar x = missing"} {
		if err := os.WriteFile(bad, []byte(in), 0600); err != nil {
			t.Fatal(err)
		}
		if files, err := instrument(args); err != nil || len(files) != 0 {
			t.Errorf("invalid source %q: got %d replacements, err=%v", in, len(files), err)
		}
	}
	for _, cfg := range []string{"", "packagefile unrelated=pkg.a\n"} {
		if err := os.WriteFile(config, []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}
		if files, err := instrument(append(args[:4:4], "missing_test.go")); err != nil || len(files) != 0 {
			t.Errorf("unrelated package %q: got %d replacements, err=%v", strings.TrimSpace(cfg), len(files), err)
		}
	}
}

// Exercise the retry with a real compiler and a deliberately broken
// transformation. The test depends only on the compiler, not a runtime API.
func TestCompileFallback(t *testing.T) {
	t.Setenv("GOPWT_DEBUG", "")
	dir := t.TempDir()
	src := filepath.Join(dir, "p.go")
	obj := filepath.Join(dir, "p.o")
	if err := os.WriteFile(src, []byte("package p\nconst Value = 42\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Let Go locate its compiler even in a -trimpath test binary.
	cmd := exec.Command("go", "tool", "compile", "-o", obj, src)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := compile(cmd, map[int][]byte{4: []byte("package p\nconst Value = missing\n")}); err != nil {
		t.Fatalf("compiling original source: %v\n%s", err, log.String())
	}
	if !strings.Contains(log.String(), "instrumented compile failed") || strings.Count(log.String(), "\n") != 1 {
		t.Errorf("expected one warning, got %q", log.String())
	}
	if _, err := os.Stat(obj); err != nil {
		t.Fatal(err)
	}
}
