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
	helpers         *helpers
	src             []byte
	start, cursor   int
	name, qualifier string
	setup, out      bytes.Buffer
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
	fmt.Fprintf(&e.setup, ".Compare(%d,%q,%d,%q)", e.pos(e.got), label(e.got), e.pos(e.want), label(e.want))
	e.got, e.want = ast.Unparen(e.got), ast.Unparen(e.want)
}

// Constants must stay in context. Passing e.g. 1<<63 or nil to a generic
// function can change its type or fail to compile. Only emit display data.
func (e *expression) constant(expr ast.Expr, tv types.TypeAndValue) {
	typ, repr := "<nil>", "<nil>"
	if v := tv.Value; v != nil {
		typ = types.TypeString(types.Default(tv.Type), (*types.Package).Name)
		switch v.Kind() {
		case constant.String:
			repr = strconv.Quote(constant.StringVal(v))
		case constant.Int:
			repr = v.ExactString()
		case constant.Float:
			f, _ := constant.Float64Val(v)
			bits := 64
			if b, ok := tv.Type.Underlying().(*types.Basic); ok && b.Kind() == types.Float32 {
				bits = 32
			}
			repr = strconv.FormatFloat(f, 'g', -1, bits)
			if lit, ok := expr.(*ast.BasicLit); ok && types.Identical(tv.Type, types.Typ[types.UntypedFloat]) {
				repr = lit.Value
			}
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
		fmt.Fprintf(&e.setup, ".Literal(%d,%q,%q)", e.pos(expr), typ, repr)
	} else {
		fmt.Fprintf(&e.setup, ".Constant(%d,%q,%q)", e.pos(expr), typ, repr)
	}
}

func (e *expression) writeUntil(p token.Pos) {
	end := e.file.Offset(p)
	e.out.Write(e.src[e.cursor:end])
	e.cursor = end
}

func (e *expression) emit(o *observation) {
	expr := o.expr
	switch o.mode {
	case constantValue:
		e.constant(expr, e.info.Types[expr])
	case captureValue, capturePointer:
		e.writeUntil(expr.Pos())
		helper := "Capture"
		if o.mode == capturePointer {
			helper = "CaptureAddress"
		}
		if o.typeArg != "" {
			helper += "[" + o.typeArg + "]"
		}
		fmt.Fprintf(&e.out, "%s%s(%s,%d,", e.qualifier, helper, e.name, e.pos(expr))
	}
	if o.group != nil {
		call := expr.(*ast.CallExpr)
		e.writeUntil(call.Lparen + 1)
		fmt.Fprintf(&e.out, "%s[%s](%s,", e.helpers.helper(len(o.group)), strings.Join(o.group, ","), e.name)
		for _, arg := range o.children {
			pos := -1
			if needsBinding(arg) {
				pos = e.pos(arg.expr)
			}
			fmt.Fprintf(&e.out, "%d,", pos)
		}
	}
	for _, child := range o.children {
		e.emit(child)
	}
	if o.group != nil {
		e.writeUntil(expr.(*ast.CallExpr).Rparen)
		e.out.WriteByte(')')
	}
	if o.mode == captureValue || o.mode == capturePointer {
		e.writeUntil(expr.End())
		e.out.WriteByte(')')
	}
}
