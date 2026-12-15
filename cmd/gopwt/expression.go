package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// setup describes the source and compile-time values. out inserts captures
// around operands in source order, leaving the original operators intact.
type expression struct {
	file            *token.File
	info            *types.Info
	src             []byte
	start, cursor   int
	name, qualifier string
	setup, out      bytes.Buffer
	conditional     bool
	got, want       ast.Expr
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
	case *ast.SliceExpr:
		p = x.Lbrack
	}
	return e.file.Offset(p) - e.start
}

func (e *expression) comparison(expr ast.Expr) {
	switch x := ast.Unparen(expr).(type) {
	case *ast.BinaryExpr:
		if x.Op == token.EQL {
			e.got, e.want = x.X, x.Y
		}
	case *ast.CallExpr:
		fn := function(e.info, x.Fun)
		if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "reflect" && fn.Name() == "DeepEqual" && len(x.Args) == 2 {
			e.got, e.want = x.Args[0], x.Args[1]
		}
	}
	if e.got == nil {
		return
	}
	label := func(x ast.Expr) string {
		s := string(e.src[e.file.Offset(x.Pos()):e.file.Offset(x.End())])
		return strings.ReplaceAll(s, "\n", "\\n")
	}
	fmt.Fprintf(&e.setup, "%s.Compare(%d,%q,%d,%q);", e.name, e.pos(e.got), label(e.got), e.pos(e.want), label(e.want))
	e.got, e.want = ast.Unparen(e.got), ast.Unparen(e.want)
}

// Constants must stay in context. Passing e.g. 1<<63 or nil to a generic
// function can change its type or fail to compile. Only emit display data.
func (e *expression) constant(expr ast.Expr, tv types.TypeAndValue) {
	if e.conditional {
		return
	}
	typ, repr := "<nil>", "<nil>"
	if v := tv.Value; v != nil {
		typ = types.TypeString(types.Default(tv.Type), (*types.Package).Name)
		switch v.Kind() {
		case constant.String:
			repr = strconv.Quote(constant.StringVal(v))
		case constant.Int:
			repr = v.ExactString()
		default:
			repr = v.String()
		}
	}
	_, literal := expr.(*ast.BasicLit)
	// Single-line literals already appear in the source. Keep them for diffs.
	if literal && !strings.Contains(repr, "\\n") {
		if expr != e.got && expr != e.want {
			return
		}
		fmt.Fprintf(&e.setup, "%s.Literal(%d,%q,%q);", e.name, e.pos(expr), typ, repr)
	} else {
		fmt.Fprintf(&e.setup, "%s.Constant(%d,%q,%q);", e.name, e.pos(expr), typ, repr)
	}
}

func (e *expression) writeUntil(p token.Pos) {
	end := e.file.Offset(p)
	e.out.Write(e.src[e.cursor:end])
	e.cursor = end
}

func (e *expression) capture(expr ast.Expr) {
	if expr == nil {
		return
	}
	expr = ast.Unparen(expr)
	tv := e.info.Types[expr]
	if !tv.IsValue() {
		return
	}
	switch tv.Type.(type) {
	case *types.Tuple, *types.Signature:
		// A generic function argument may need the callee for inference.
		return
	}
	if tv.Value != nil || tv.IsNil() {
		e.constant(expr, tv)
		// Constant len/cap/unsafe.Sizeof can have unevaluated operands.
		if _, ok := expr.(*ast.BinaryExpr); !ok {
			return
		}
	}
	// An elided composite literal such as the inner {x} in [][]int{{x}}
	// is only valid inside its enclosing literal.
	lit, composite := expr.(*ast.CompositeLit)
	wrap := tv.Value == nil && (!composite || lit.Type != nil) && !e.needsContext(expr)
	if wrap {
		e.writeUntil(expr.Pos())
		fmt.Fprintf(&e.out, "%sCapture(%s,%d,", e.qualifier, e.name, e.pos(expr))
	}
	e.children(expr)
	if wrap {
		e.writeUntil(expr.End())
		e.out.WriteByte(')')
	}
}

func (e *expression) children(expr ast.Expr) {
	switch x := expr.(type) {
	case *ast.BinaryExpr:
		e.capture(x.X)
		prev := e.conditional
		if x.Op == token.LAND || x.Op == token.LOR {
			e.conditional = true
		}
		e.capture(x.Y)
		e.conditional = prev
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			e.capture(x.X)
		} else if _, ok := ast.Unparen(x.X).(*ast.Ident); ok {
			// Observe the original &x once. In particular never read p
			// through &*p, which is valid even for nil p.
			e.writeUntil(x.Pos())
			fmt.Fprintf(&e.out, "%sCaptureAddress(%s,%d,", e.qualifier, e.name, e.pos(x.X))
			e.writeUntil(x.End())
			e.out.WriteByte(')')
		}
	case *ast.StarExpr:
		e.capture(x.X)
	case *ast.SelectorExpr:
		// Qualified package names are not values.
		e.capture(x.X)
	case *ast.CallExpr:
		// Leave callees and implicit pointer receivers intact. unsafe
		// intrinsics can require an exact selector or conversion as input.
		if e.info.Types[x.Fun].IsBuiltin() {
			if _, ok := x.Fun.(*ast.Ident); !ok {
				return
			}
		}
		for _, arg := range x.Args {
			e.capture(arg)
		}
	case *ast.IndexExpr:
		e.container(x.X)
		e.capture(x.Index)
	case *ast.SliceExpr:
		e.container(x.X)
		e.capture(x.Low)
		e.capture(x.High)
		e.capture(x.Max)
	case *ast.CompositeLit:
		_, isMap := e.info.TypeOf(x).Underlying().(*types.Map)
		for _, elt := range x.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if isMap {
					e.capture(kv.Key)
				}
				elt = kv.Value
			}
			e.capture(elt)
		}
	}
}

func (e *expression) container(x ast.Expr) {
	tv := e.info.Types[x]
	if _, array := tv.Type.Underlying().(*types.Array); array && tv.Addressable() {
		e.writeUntil(x.Pos())
		fmt.Fprintf(&e.out, "(*%sCaptureAddress(%s,%d,&", e.qualifier, e.name, e.pos(x))
		e.writeUntil(x.End())
		e.out.WriteString("))")
		return
	}
	e.capture(x)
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
