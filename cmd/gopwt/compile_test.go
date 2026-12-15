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
	in := "\xef\xbb\xbfpackage sample\nimport (\"testing\"; \"github.com/ToQoz/gopwt/assert\")\nfunc TestBOM(t *testing.T) { assert.OK(t, 1 == 2) }\n"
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

// Simulate a legacy package and a partly compatible package. The second
// passes the symbol check but lacks the methods used by generated code.
func testIncompatibleRuntime(t *testing.T, tool string) {
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module "+assertPath+"\n\ngo 1.25.0\n")
	write("client_test.go", "package assert_test\nimport (\"testing\"; \""+assertPath+"\")\n"+
		"func TestClient(t *testing.T) { assert.OK(t, 1 == 1) }\n")
	for _, tc := range []struct{ extra, diagnostic string }{
		{"", "missing Recorder"},
		{"type Recorder struct{}\nfunc Capture(){}\nfunc CaptureAddress(){}\n", "instrumented compile failed"},
	} {
		write("assert.go", "package assert\nimport \"testing\"\nfunc OK(t *testing.T, ok bool) { t.Log(\"original called\") }\n"+tc.extra)
		cmd := exec.Command("go", "test", tool, "-v", "-count=1", ".")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte(tc.diagnostic)) || !bytes.Contains(out, []byte("original called")) {
			t.Fatalf("expected %q and a working assertion, got %v\n%s", tc.diagnostic, err, out)
		}
	}
}
