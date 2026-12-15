package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
)

// rewrite edits byte ranges in the original file. The AST is read-only.
// A fresh recorder belongs to each evaluation, even in loops and defers.
func rewrite(file *token.File, root *ast.File, info *types.Info, src []byte) []byte {
	name := "__gopwt"
	for bytes.Contains(src, []byte(name)) || info.Scopes[root].Parent().Lookup(name+"Pkg") != nil {
		name += "_"
	}
	var out bytes.Buffer
	cursor := 0
	dot := false
	ast.PreorderStack(root, nil, func(n ast.Node, stack []ast.Node) bool {
		var call *ast.CallExpr
		header, delayed := false, false
		switch s := n.(type) {
		case *ast.GoStmt:
			call, delayed = s.Call, true
		case *ast.DeferStmt:
			call, delayed = s.Call, true
		case *ast.ExprStmt:
			call, _ = ast.Unparen(s.X).(*ast.CallExpr)
			if call == nil || s.X != call {
				return true
			}
			switch stack[len(stack)-1].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt:
			default:
				header = true
			}
		default:
			return true
		}
		if len(call.Args) < 2 {
			return true
		}
		fn := function(info, call.Fun)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != assertPath ||
			(fn.Name() != "OK" && fn.Name() != "Require") {
			return true
		}
		qualifier := name + "Pkg."
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			qualifier = sel.X.(*ast.Ident).Name + "."
		} else {
			dot = true
		}

		start, end := file.Offset(call.Pos()), file.Offset(call.End())
		e := expression{file: file, info: info, src: src, start: start, cursor: file.Offset(call.Fun.End()), name: name, qualifier: qualifier}
		e.comparison(call.Args[1])
		e.capture(call.Args[1])
		out.Write(src[cursor:file.Offset(n.Pos())])
		// Only a simple statement fits in an if, switch or for header.
		if header {
			out.WriteString("func()")
		}
		fmt.Fprintf(&out, "{%s:=%sNewRecorder(%q);", name, qualifier, string(src[start:end]))
		if delayed {
			// The call stack at reporting time no longer identifies the statement.
			fmt.Fprintf(&out, "%s.Location=%q;", name, fmt.Sprintf("%s:%d", filepath.Base(file.Name()), file.Line(n.Pos())))
		}
		out.Write(e.setup.Bytes())
		// Keep go/defer immediately before the final call so t, the condition,
		// and variadic messages are evaluated now, in the calling goroutine.
		out.Write(src[file.Offset(n.Pos()):start])
		fmt.Fprintf(&out, "%s.%s", name, fn.Name())
		out.Write(e.out.Bytes())
		out.Write(src[e.cursor:end])
		out.WriteByte('}')
		if header {
			out.WriteString("()")
		}
		cursor = end
		return false
	})
	if cursor == 0 {
		return nil
	}
	out.Write(src[cursor:])
	var result bytes.Buffer
	fmt.Fprintf(&result, "//line %s:1\n", file.Name())
	if dot {
		// An unqualified Capture or NewRecorder may resolve to a local
		// declaration. Give generated code its own file-scoped import and
		// keep the original dot import used even if we replaced every call.
		at := file.Offset(root.Name.End())
		result.Write(out.Next(at))
		fmt.Fprintf(&result, ";import %sPkg %q", name, assertPath)
	}
	result.Write(out.Bytes())
	if dot {
		result.WriteString("\nvar _ = OK\n")
	}
	return result.Bytes()
}

// function resolves package functions, excluding methods and shadowed imports.
func function(info *types.Info, expr ast.Expr) *types.Func {
	var id *ast.Ident
	switch x := expr.(type) {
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
