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
	scope           *types.Scope
	src             []byte
	start, cursor   int
	name, qualifier string
	setup, out      bytes.Buffer
	conditional     bool
	lastEffect      token.Pos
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

// Calls, receives and short-circuit operations have lexical ordering in
// Go. Ordinary reads do not. Turning the read of n in n == inc() into
// Capture(n) would force it to happen before inc(). Leave such reads alone.
func (e *expression) findEffects(args []ast.Expr) {
	for _, arg := range args {
		ast.Inspect(arg, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				if e.info.Types[x.Fun].IsType() {
					return true
				}
				if id, ok := x.Fun.(*ast.Ident); ok && e.info.Types[id].IsBuiltin() && (id.Name == "len" || id.Name == "cap") {
					return true
				}
				e.lastEffect = max(e.lastEffect, x.Lparen)
			case *ast.UnaryExpr:
				if x.Op == token.ARROW {
					e.lastEffect = max(e.lastEffect, x.OpPos)
				}
			}
			return true
		})
	}
}

// Results of already ordered operations can be recorded before the next
// call. This includes sums like next()+next(), but not n+next().
func (e *expression) ordered(expr ast.Expr) bool {
	if e.info.Types[expr].Value != nil || e.info.Types[expr].IsNil() {
		return true
	}
	switch x := ast.Unparen(expr).(type) {
	case *ast.CallExpr:
		return !e.info.Types[x.Fun].IsType() && !e.info.Types[x.Fun].IsBuiltin()
	case *ast.BinaryExpr:
		return x.Op == token.LAND || x.Op == token.LOR || e.ordered(x.X) && e.ordered(x.Y)
	case *ast.UnaryExpr:
		return x.Op == token.ARROW || x.Op != token.AND && e.ordered(x.X)
	}
	return false
}

func (e *expression) capture(expr ast.Expr) {
	if expr == nil {
		return
	}
	expr = ast.Unparen(expr)
	tv := e.info.Types[expr]
	if !tv.IsValue() || expr.End() <= e.lastEffect && !e.ordered(expr) {
		return
	}
	switch tv.Type.(type) {
	case *types.Tuple, *types.Signature:
		// A generic function argument may need the callee for inference.
		return
	}
	if tv.Value != nil || tv.IsNil() {
		// A boolean on a short-circuit path must be recorded at run time.
		// Keep the constant subtree intact, including unevaluated operands.
		if e.conditional && tv.Value != nil && types.Identical(types.Default(tv.Type), types.Typ[types.Bool]) {
			e.writeUntil(expr.Pos())
			fmt.Fprintf(&e.out, "%sCapture(%s,%d,", e.qualifier, e.name, e.pos(expr))
			e.writeUntil(expr.End())
			e.out.WriteByte(')')
			return
		}
		e.constant(expr, tv)
		// Constant len/cap/unsafe.Sizeof can have unevaluated operands.
		if _, ok := expr.(*ast.BinaryExpr); !ok {
			return
		}
	}
	// An elided composite literal such as the inner {x} in [][]int{{x}}
	// is only valid inside its enclosing literal.
	lit, composite := expr.(*ast.CompositeLit)
	wrap := tv.Value == nil && (!composite || lit.Type != nil)
	typeArg := ""
	if wrap && e.needsContext(expr) {
		typeArg = e.typeArgument(expr)
		wrap = typeArg != ""
	}
	if wrap {
		e.writeUntil(expr.Pos())
		helper := "Capture"
		if x, ok := expr.(*ast.UnaryExpr); ok && x.Op == token.AND {
			helper = "CaptureAddress"
		}
		fmt.Fprintf(&e.out, "%s%s%s(%s,%d,", e.qualifier, helper, typeArg, e.name, e.pos(expr))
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
		if x.Op != token.LAND && x.Op != token.LOR {
			e.capture(x.X)
			e.capture(x.Y)
			return
		}
		// The left operand must be evaluated before the right one.
		prev, last := e.conditional, e.lastEffect
		e.lastEffect = token.NoPos
		e.findEffects([]ast.Expr{x.X})
		e.capture(x.X)
		e.lastEffect, e.conditional = last, true
		e.capture(x.Y)
		e.conditional = prev
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			e.capture(x.X)
			return
		}
		// Do not turn an address computation into a load.
		switch operand := ast.Unparen(x.X).(type) {
		case *ast.IndexExpr:
			e.capture(operand.Index)
		case *ast.CompositeLit:
			e.children(operand)
		}
	case *ast.StarExpr:
		e.capture(x.X)
	case *ast.SelectorExpr:
		// Copying a struct to observe s.field reads unrelated fields.
		// Reading just the selected field can be safe concurrently.
		if !e.info.Types[x.X].Addressable() {
			e.capture(x.X)
		}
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
	_, array := tv.Type.Underlying().(*types.Array)
	_, param := types.Unalias(tv.Type).(*types.TypeParam)
	if (array || param) && tv.Addressable() {
		// An indexed array need only read one element. Keep slices of
		// arrays addressable and never observe the rest of the array.
		return
	}
	e.capture(x)
}

// Use an explicit type argument only when the same type name is visible
// at the call site. A local declaration may shadow even a predeclared type.
func (e *expression) typeArgument(expr ast.Expr) string {
	t := types.Default(e.info.TypeOf(expr))
	var name string
	switch v := t.(type) {
	case *types.Basic:
		name = v.Name()
	case *types.Named:
		name = v.Obj().Name()
	case *types.TypeParam:
		name = v.Obj().Name()
	default:
		return ""
	}
	scope := e.scope.Innermost(expr.Pos())
	if scope == nil {
		return ""
	}
	_, obj := scope.LookupParent(name, expr.Pos())
	if tn, ok := obj.(*types.TypeName); ok && types.Identical(tn.Type(), t) {
		return "[" + name + "]"
	}
	// Use the file's actual import alias, unless it is shadowed here.
	named, ok := t.(*types.Named)
	if ok && named.Obj().Exported() && named.TypeArgs().Len() == 0 {
		for _, alias := range e.scope.Names() {
			_, obj := scope.LookupParent(alias, expr.Pos())
			if pkg, ok := obj.(*types.PkgName); ok && pkg.Imported() == named.Obj().Pkg() {
				return "[" + alias + "." + name + "]"
			}
		}
	}
	return ""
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
