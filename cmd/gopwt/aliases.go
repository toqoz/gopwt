package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Only follow local variables initialized directly from an assertion.
// Resolve by object identity across the entire file, including closures.
// A write anywhere or taking the address rules out static dispatch.
func (p *planner) assertionAliases(file *ast.File) map[types.Object]*types.Func {
	aliases := make(map[types.Object]*types.Func)
	forget := func(x ast.Expr) {
		if id, ok := ast.Unparen(x).(*ast.Ident); ok {
			delete(aliases, p.info.Uses[id])
		}
	}
	define := func(id *ast.Ident, init ast.Expr) {
		v, ok := p.info.Defs[id].(*types.Var)
		if !ok || v.Parent() == p.pkg.Scope() {
			return
		}
		// Defined function types may have methods with pointer receivers.
		if _, ok := types.Unalias(v.Type()).(*types.Signature); !ok {
			return
		}
		if fn := function(p.info, init); isAssertion(fn) {
			aliases[v] = fn
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ValueSpec:
			if len(x.Names) == len(x.Values) {
				for i, id := range x.Names {
					define(id, x.Values[i])
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range x.Lhs {
				forget(lhs)
				if id, ok := lhs.(*ast.Ident); ok && x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
					define(id, x.Rhs[i])
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				forget(x.Key)
				forget(x.Value)
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				forget(x.X)
			}
		}
		return true
	})
	return aliases
}

func isAssertion(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == assertPath && (fn.Name() == "OK" || fn.Name() == "Require")
}
