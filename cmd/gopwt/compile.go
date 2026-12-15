package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	goversion "go/version"
	"io"
	"os"
	"runtime"
	"strings"
)

const assertPath = "github.com/ToQoz/gopwt/assert"

// instrument returns replacements indexed by compiler argument number.
func instrument(args []string) (changes map[int][]byte, err error) {
	// go/importer can panic on an unsupported export format. Never pass
	// partially rewritten files to the compiler if analysis fails.
	defer func() {
		if cause := recover(); cause != nil {
			changes = nil
			err = fmt.Errorf("source analysis failed: %v", cause)
		}
	}()
	// cmd/go puts all Go source paths at the end of the compile command.
	start := len(args)
	tests := false
	for start > 0 && strings.HasSuffix(args[start-1], ".go") {
		start--
		tests = tests || strings.HasSuffix(args[start], "_test.go")
	}
	if !tests {
		return nil, nil
	}

	var cfg, pkg, compiler string
	for i, arg := range args[:start] {
		switch arg {
		case "-goversion":
			compiler = args[i+1]
		case "-importcfg":
			cfg = args[i+1]
		case "-p":
			pkg = args[i+1]
		}
	}
	if cfg == "" {
		return nil, nil
	}
	data, err := os.ReadFile(cfg)
	if err != nil {
		return nil, err
	}
	archives := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if s, ok := strings.CutPrefix(line, "packagefile "); ok {
			path, name, _ := strings.Cut(s, "=")
			archives[path] = name
		}
	}
	if archives[assertPath] == "" {
		return nil, nil
	}

	if goversion.IsValid(compiler) && goversion.IsValid(runtime.Version()) && goversion.Lang(compiler) != goversion.Lang(runtime.Version()) {
		return nil, fmt.Errorf("gopwt built with %s, compiler is %s; rebuild gopwt with the current Go toolchain", runtime.Version(), compiler)
	}

	fset := token.NewFileSet()
	var files []*ast.File
	sources := map[int][]byte{}
	for i := start; i < len(args); i++ {
		src, err := os.ReadFile(args[i])
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(fset, args[i], src, parser.SkipObjectResolution)
		if err != nil {
			debugSkip(pkg, err)
			return nil, nil // Let the compiler diagnose invalid source.
		}
		files = append(files, file)
		if strings.HasSuffix(args[i], "_test.go") {
			sources[i] = src
		}
	}
	// Read the compiler's exact export data. Resolving through go list here
	// would re-enter the toolchain and lose the caller's build configuration.
	arch := os.Getenv("GOARCH")
	if arch == "" {
		arch = runtime.GOARCH
	}
	conf := types.Config{
		Sizes: types.SizesFor("gc", arch),
		Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
			return os.Open(archives[path])
		}),
	}
	info := &types.Info{
		Uses:   map[*ast.Ident]types.Object{},
		Scopes: map[ast.Node]*types.Scope{},
		Types:  map[ast.Expr]types.TypeAndValue{},
	}
	checked, err := conf.Check(pkg, fset, files, info)
	if err != nil {
		debugSkip(pkg, err)
		return nil, nil // Never instrument a partially resolved expression.
	}
	for _, imp := range checked.Imports() {
		if imp.Path() == assertPath {
			for _, name := range []string{"Recorder", "Capture", "CaptureAddress"} {
				if imp.Scope().Lookup(name) == nil {
					return nil, fmt.Errorf("incompatible %s (missing %s); use matching versions of assert and gopwt", assertPath, name)
				}
			}
		}
	}
	changes = map[int][]byte{}
	for i, src := range sources {
		file := files[i-start]
		if out := rewrite(fset.File(file.Pos()), file, info, src); out != nil {
			changes[i] = out
		}
	}
	return changes, nil
}

func debugSkip(pkg string, err error) {
	if os.Getenv("GOPWT_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "gopwt: skipping instrumentation of %s: %v\n", pkg, err)
	}
}
