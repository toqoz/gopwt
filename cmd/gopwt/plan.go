package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

// The planner only reads the original, type-checked tree. A parent can be left
// untouched while its children are observed in their own evaluation contexts.
type planner struct {
	info  *types.Info
	pkg   *types.Package
	files *token.FileSet
	scope *types.Scope
}

type captureMode uint8

const (
	descend captureMode = iota
	constantValue
	captureValue
	capturePointer
	// An ordinary read or a potentially panicking operation before another
	// effect. Only observe it if we can bind a whole list of values together.
	pending
)

type observation struct {
	expr        ast.Expr
	mode        captureMode
	typeArg     string
	conditional bool
	split       bool // perform integer arithmetic on operands bound in the same assignment
	children    []*observation
	branch      *branchComparison
	group       []string // parameter types for a single, simultaneous argument capture
}

// Only effects in the same evaluation context matter. In f(n) == g(), n
// must be read by f before g runs. In f(n,g()), n may be read after g.
func (p *planner) lastEffect(args ...ast.Expr) token.Pos {
	var last token.Pos
	for _, arg := range args {
		ast.Inspect(arg, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				if p.info.Types[x].Value != nil {
					return false
				}
				if p.info.Types[x.Fun].IsType() {
					return true
				}
				if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok && p.info.Types[x.Fun].IsBuiltin() && (id.Name == "len" || id.Name == "cap") {
					return true
				}
				last = max(last, x.Lparen)
				if !p.info.Types[x.Fun].IsBuiltin() {
					return false
				}
			case *ast.UnaryExpr:
				if x.Op == token.ARROW {
					last = max(last, x.OpPos)
					return false
				}
			case *ast.BinaryExpr:
				if x.Op == token.LAND || x.Op == token.LOR {
					last = max(last, x.OpPos)
					return false
				}
			}
			return true
		})
	}
	return last
}

// Even if both operands are calls, evaluating their quotient before the
// next call can cause an early panic. The same applies to interface equality.
func (p *planner) mayPanic(x *ast.BinaryExpr) bool {
	switch x.Op {
	case token.QUO, token.REM:
		// A valid integer constant divisor cannot be zero.
		v := p.info.Types[x.Y].Value
		return v == nil || constant.Sign(v) == 0
	case token.SHL, token.SHR:
		typ, ok := p.info.TypeOf(x.Y).Underlying().(*types.Basic)
		return p.info.Types[x.Y].Value == nil && (!ok || typ.Info()&types.IsUnsigned == 0)
	case token.EQL, token.NEQ:
		return !p.info.Types[x.X].IsNil() && !p.info.Types[x.Y].IsNil() &&
			(containsInterface(p.info.TypeOf(x.X)) || containsInterface(p.info.TypeOf(x.Y)))
	}
	return false
}

func containsInterface(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Interface:
		return true
	case *types.Array:
		return containsInterface(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if containsInterface(u.Field(i).Type()) {
				return true
			}
		}
	}
	return false
}

func (p *planner) ordered(expr ast.Expr) bool {
	expr = ast.Unparen(expr)
	if v := p.info.Types[expr]; v.Value != nil || v.IsNil() {
		return true
	}
	switch x := expr.(type) {
	case *ast.CallExpr:
		return !p.info.Types[x.Fun].IsType() && !p.info.Types[x.Fun].IsBuiltin()
	case *ast.BinaryExpr:
		return x.Op == token.LAND || x.Op == token.LOR || !p.mayPanic(x) && p.ordered(x.X) && p.ordered(x.Y)
	case *ast.UnaryExpr:
		return x.Op == token.ARROW || x.Op != token.AND && p.ordered(x.X)
	}
	return false
}

// A multiplication feeding an addition can have no rounded intermediate
// result. Keep the arithmetic intact until an explicit conversion or call.
func (p *planner) fused(x *ast.BinaryExpr) bool {
	if x.Op != token.ADD && x.Op != token.SUB {
		return false
	}
	if b, ok := p.info.TypeOf(x).Underlying().(*types.Basic); ok && b.Info()&(types.IsFloat|types.IsComplex) == 0 {
		return false
	}
	return product(x.X) || product(x.Y)
}

func product(expr ast.Expr) bool {
	switch x := ast.Unparen(expr).(type) {
	case *ast.BinaryExpr:
		return x.Op == token.MUL
	case *ast.UnaryExpr:
		return (x.Op == token.ADD || x.Op == token.SUB) && product(x.X)
	}
	return false
}

func (p *planner) plan(expr ast.Expr, last token.Pos, conditional bool) *observation {
	expr = ast.Unparen(expr)
	o := &observation{expr: expr, conditional: conditional}
	tv := p.info.Types[expr]
	if !tv.IsValue() {
		return o
	}
	switch tv.Type.(type) {
	case *types.Tuple, *types.Signature:
		return o
	}
	if tv.Value != nil || tv.IsNil() {
		// Constant len/cap/unsafe.Sizeof may have unevaluated operands.
		o.mode = constantValue
		if conditional {
			// A skipped path may supply hidden constant metadata but no
			// diagram markers. Observe boolean results only if evaluated.
			if tv.Value != nil && types.Identical(types.Default(tv.Type), types.Typ[types.Bool]) {
				o.mode = captureValue
				if x, ok := expr.(*ast.BinaryExpr); ok {
					switch x.Op {
					case token.LAND, token.LOR:
						p.children(o, expr, last)
					case token.EQL:
						for _, arg := range []ast.Expr{x.X, x.Y} {
							o.children = append(o.children, &observation{expr: ast.Unparen(arg), mode: constantValue, conditional: true})
						}
					}
				}
			}
			return o
		}
		if _, ok := expr.(*ast.BinaryExpr); !ok {
			return o
		}
	} else {
		o.mode = captureValue
		if lit, ok := expr.(*ast.CompositeLit); ok && lit.Type == nil {
			o.mode = descend
		} else if expr.End() <= last && !p.ordered(expr) {
			o.mode = pending
		} else if p.needsContext(expr) {
			o.typeArg = p.typeName(types.Default(tv.Type), expr.Pos())
			if o.typeArg == "" {
				o.mode = descend
			}
		} else if x, ok := expr.(*ast.UnaryExpr); ok && x.Op == token.AND {
			o.mode = capturePointer
		}
	}
	p.children(o, expr, last)
	return o
}

func (p *planner) children(o *observation, expr ast.Expr, last token.Pos) {
	add := func(arg ast.Expr) {
		if arg != nil {
			o.children = append(o.children, p.plan(arg, last, o.conditional))
		}
	}
	switch x := expr.(type) {
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			o.children = append(o.children, p.logicalOperand(x.X, o.conditional), p.logicalOperand(x.Y, true))
		} else if !p.fused(x) {
			add(x.X)
			add(x.Y)
		}
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			if x.Op == token.ARROW {
				last = p.lastEffect(x.X)
			}
			add(x.X)
			return
		}
		// Address computations must never turn into loads.
		switch v := ast.Unparen(x.X).(type) {
		case *ast.IndexExpr:
			add(v.Index)
		case *ast.CompositeLit:
			p.children(o, v, last)
		}
	case *ast.StarExpr:
		add(x.X)
	case *ast.SelectorExpr:
		if !p.info.Types[x.X].Addressable() {
			add(x.X)
		}
	case *ast.CallExpr:
		fun := p.info.Types[x.Fun]
		if fun.IsBuiltin() {
			if _, ok := ast.Unparen(x.Fun).(*ast.Ident); !ok {
				return
			}
		}
		call := !fun.IsBuiltin() && !fun.IsType()
		if call {
			last = p.lastEffect(x.Args...)
		}
		for _, arg := range x.Args {
			add(arg)
		}
		if call {
			o.group = p.group(x, o.children)
		}
	case *ast.IndexExpr:
		if p.container(x.X) {
			add(x.X)
		}
		add(x.Index)
	case *ast.SliceExpr:
		if p.container(x.X) {
			add(x.X)
		}
		add(x.Low)
		add(x.High)
		add(x.Max)
	case *ast.CompositeLit:
		_, isMap := p.info.TypeOf(x).Underlying().(*types.Map)
		for _, elt := range x.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if isMap {
					add(kv.Key)
				}
				elt = kv.Value
			}
			add(elt)
		}
	}
}

func (p *planner) container(x ast.Expr) bool {
	tv := p.info.Types[x]
	_, array := tv.Type.Underlying().(*types.Array)
	_, param := types.Unalias(tv.Type).(*types.TypeParam)
	return !tv.Addressable() || !array && !param
}

// Comparisons produce untyped booleans and a shifted constant can acquire
// its type from the surrounding expression. A generic call would prematurely
// default them to bool and int. Keep those operands in their original context.
func (p *planner) needsContext(expr ast.Expr) bool {
	expr = ast.Unparen(expr)
	switch x := expr.(type) {
	case *ast.BinaryExpr:
		switch x.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return !types.Identical(types.Default(p.info.TypeOf(x)), types.Typ[types.Bool])
		}
		if x.Op == token.SHL || x.Op == token.SHR {
			return p.info.Types[x.X].Value != nil || p.needsContext(x.X)
		}
		return p.needsContext(x.X) || p.needsContext(x.Y)
	case *ast.UnaryExpr:
		return p.needsContext(x.X)
	}
	return false
}
