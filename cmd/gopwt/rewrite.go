package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

// rewrite edits byte ranges in the original file. It never prints the AST.
// Each assertion gets a block-local recorder, even inside a loop.
func rewrite(file *token.File, root *ast.File, info *types.Info, src []byte) []byte {
	name := "__gopwt"
	for bytes.Contains(src, []byte(name)) {
		name += "_"
	}
	var out bytes.Buffer
	cursor := 0
	ast.PreorderStack(root, nil, func(n ast.Node, stack []ast.Node) bool {
		stmt, ok := n.(*ast.ExprStmt)
		if !ok {
			return true
		}
		// A block cannot replace the simple statement in an if/for header.
		switch stack[len(stack)-1].(type) {
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt:
		default:
			return true
		}
		call, ok := stmt.X.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		fn := function(info, call.Fun)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != assertPath {
			return true
		}
		if fn.Name() != "OK" && fn.Name() != "Require" {
			return true
		}
		qualifier := ""
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			qualifier = sel.X.(*ast.Ident).Name + "."
		}
		if cursor == 0 {
			fmt.Fprintf(&out, "//line %s:1\n", file.Name())
		}
		start, end := file.Offset(call.Pos()), file.Offset(call.End())
		out.Write(src[cursor:start])
		e := expression{
			file: file, info: info, src: src, out: &out,
			start: start, cursor: file.Offset(call.Fun.End()), name: name, qualifier: qualifier,
		}
		got, want := e.operands(call.Args[1])
		fmt.Fprintf(&out, "{%s:=%sNewRecorder(%q,%d,%d);", name, qualifier, string(src[start:end]), got, want)
		// Supply string literals for the diff without changing their type
		// or substituting anything into the original comparison.
		if bin, ok := ast.Unparen(call.Args[1]).(*ast.BinaryExpr); ok && bin.Op == token.EQL {
			for _, op := range []ast.Expr{bin.X, bin.Y} {
				if v := info.Types[op].Value; v != nil && v.Kind() == constant.String {
					fmt.Fprintf(&out, "%s.Record(%d,%q);", name, e.pos(op), constant.StringVal(v))
				}
			}
		}
		fmt.Fprintf(&out, "%s.%s", name, fn.Name())
		e.capture(call.Args[1])
		out.Write(src[e.cursor:end])
		out.WriteByte('}')
		cursor = end
		return false
	})
	if cursor == 0 {
		return nil
	}
	out.Write(src[cursor:])
	return out.Bytes()
}

func function(info *types.Info, e ast.Expr) *types.Func {
	var id *ast.Ident
	switch x := e.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		base, ok := x.X.(*ast.Ident)
		if !ok {
			return nil
		}
		if _, ok := info.Uses[base].(*types.PkgName); !ok {
			return nil
		}
		id = x.Sel
	}
	fn, _ := info.Uses[id].(*types.Func)
	return fn
}

type expression struct {
	file            *token.File
	info            *types.Info
	src             []byte
	out             *bytes.Buffer
	start, cursor   int
	name, qualifier string
}

func (e *expression) pos(expr ast.Expr) int {
	expr = ast.Unparen(expr)
	p := expr.Pos()
	switch x := expr.(type) {
	case *ast.BinaryExpr:
		p = x.OpPos
	case *ast.SelectorExpr:
		p = x.Sel.Pos()
	case *ast.IndexExpr:
		p = x.Lbrack
	}
	return e.file.Offset(p) - e.start
}

func (e *expression) operands(expr ast.Expr) (int, int) {
	switch x := ast.Unparen(expr).(type) {
	case *ast.BinaryExpr:
		if x.Op == token.EQL {
			return e.pos(x.X), e.pos(x.Y)
		}
	case *ast.CallExpr:
		if fn := function(e.info, x.Fun); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "reflect" && fn.Name() == "DeepEqual" && len(x.Args) == 2 {
			return e.pos(x.Args[0]), e.pos(x.Args[1])
		}
	}
	return -1, -1
}

// Capture only evaluated, single-valued operands. Wrapping a constant can
// change its default type or turn a compile-time operation into a runtime one.
func (e *expression) capture(expr ast.Expr) {
	expr = ast.Unparen(expr)
	tv := e.info.Types[expr]
	if !tv.IsValue() || tv.Value != nil || tv.IsNil() {
		return
	}
	switch tv.Type.(type) {
	case *types.Tuple, *types.Signature:
		// A generic function argument may depend on the callee for inference.
		return
	}
	if e.needsContext(expr) {
		return
	}
	e.out.Write(e.src[e.cursor:e.file.Offset(expr.Pos())])
	fmt.Fprintf(e.out, "%sCapture(%s,%d,", e.qualifier, e.name, e.pos(expr))
	e.cursor = e.file.Offset(expr.Pos())
	switch x := expr.(type) {
	case *ast.BinaryExpr:
		e.capture(x.X)
		e.capture(x.Y)
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			e.capture(x.X)
		}
	case *ast.CallExpr:
		// Leave the callee intact, including any implicit pointer receiver.
		// Builtins may require special argument syntax or addressability.
		if !e.info.Types[x.Fun].IsBuiltin() {
			for _, arg := range x.Args {
				e.capture(arg)
			}
		}
	case *ast.IndexExpr:
		// Keep the indexed value addressable. The index alone is an rvalue.
		e.capture(x.Index)
	}
	end := e.file.Offset(expr.End())
	e.out.Write(e.src[e.cursor:end])
	e.out.WriteByte(')')
	e.cursor = end
}

// Comparisons produce untyped booleans and a shifted constant can acquire
// its type from the surrounding expression. A generic call would prematurely
// default them to bool and int. Keep those operands in their original context.
func (e *expression) needsContext(expr ast.Expr) bool {
	expr = ast.Unparen(expr)
	switch x := expr.(type) {
	case *ast.BinaryExpr:
		switch x.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return !types.Identical(types.Default(e.info.TypeOf(x)), types.Typ[types.Bool])
		}
		if x.Op == token.SHL || x.Op == token.SHR {
			return e.info.Types[x.X].Value != nil || e.needsContext(x.X)
		}
		return e.needsContext(x.X) || e.needsContext(x.Y)
	case *ast.UnaryExpr:
		return e.needsContext(x.X)
	}
	return false
}
