package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the planner without a compiler subprocess. A missing parent
// observation must not suppress a usable call result underneath it.
func TestPlan(t *testing.T) {
	cases := []struct {
		args     string
		mode     captureMode
		children []captureMode
	}{
		{"n + next(), next()", pending, []captureMode{pending, captureValue}},
		{"next()/next(), next()", pending, []captureMode{captureValue, captureValue}},
		{"next()/2, next()", captureValue, []captureMode{captureValue, constantValue}},
		{"next()<<next(), next()", pending, []captureMode{captureValue, captureValue}},
		{"a == a, next()", pending, []captureMode{pending, pending}},
		{"b && n>0, next()", captureValue, []captureMode{captureValue, captureValue}},
		{"f*f + f", captureValue, nil},
		{"float64(f*f) + f", captureValue, []captureMode{captureValue, captureValue}},
		{"n*n+n", captureValue, []captureMode{captureValue, captureValue}},
		{"n + next()", captureValue, []captureMode{pending, captureValue}},
		{"useInt(n), next()", captureValue, []captureMode{captureValue}},
	}
	var source strings.Builder
	source.WriteString(`package p
var n int
var f float64
var a any
var b bool
func next() int { return 1 }
func use(...any) {}
func useInt(n int) int { return n }
func test() {
`)
	for _, tc := range cases {
		fmt.Fprintf(&source, "use(%s)\n", tc.args)
	}
	source.WriteString("}")
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "p.go", source.String(), 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Scopes: map[ast.Node]*types.Scope{}}
	pkg, err := new(types.Config).Check("p", files, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	p := planner{files: files, pkg: pkg, info: info, scope: info.Scopes[file]}
	stmts := file.Decls[len(file.Decls)-1].(*ast.FuncDecl).Body.List
	for i, stmt := range stmts {
		call := stmt.(*ast.ExprStmt).X.(*ast.CallExpr)
		node := p.plan(call.Args[0], p.lastEffect(call.Args...), false)
		want := cases[i]
		if node.mode != want.mode || len(node.children) != len(want.children) {
			t.Errorf("%s: mode %d, children %d, want %+v", types.ExprString(node.expr), node.mode, len(node.children), want)
			continue
		}
		for j, child := range node.children {
			if child.mode != want.children[j] {
				t.Errorf("%s: child %d mode %d, want %d", types.ExprString(node.expr), j, child.mode, want.children[j])
			}
		}
	}
}

// Generate real calls, including a local alias that can collide with helper
// parameters. Check that values reach both the original call and its diagram.
func testWideCalls(t *testing.T, tool string) {
	t.Helper()
	sizes := []int{2, 20, 32, 128}
	var src strings.Builder
	src.WriteString(`package wide
import (
 "testing"
 r "github.com/ToQoz/gopwt/v3/assert"
)
type number int64
func TestWide(t *testing.T) {
  n:=number(511)
  calls:=0
  next:=func() number { calls++; return 701 }
  sum:=func(xs ...number) number {var s number; for _,x:=range xs {s+=x};return s}
`)
	for _, n := range sizes {
		fmt.Fprintf(&src, "r.OK(t, sum(n,%snext()) == 0)\n", strings.Repeat("1,", n-2))
	}
	fmt.Fprintf(&src, `if calls!=%d { t.Fatalf("calls=%%d",calls) }
}`, len(sizes))
	file := filepath.Join(t.TempDir(), "wide_test.go")
	if err := os.WriteFile(file, []byte(src.String()), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "test", "-count=1", tool, file).CombinedOutput()
	logs := string(out)
	if err == nil || strings.Contains(logs, "calls=") || strings.Contains(logs, "compiling original") || strings.Count(logs, "   511\n") != len(sizes) {
		t.Fatalf("missing arguments in wide calls: %v\n%s", err, logs)
	}
	for _, n := range sizes {
		if !strings.Contains(logs, fmt.Sprintf("+%d\n", 511+701+n-2)) {
			t.Errorf("wrong result for %d arguments:\n%s", n, logs)
		}
	}
}
