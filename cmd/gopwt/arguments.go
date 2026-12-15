package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// A type may be hidden by a local declaration, inaccessible from this package
// or imported under a different name. Verify the spelling at the call site.
func (p *planner) typeName(t types.Type, pos token.Pos) string {
	name := types.TypeString(t, func(pkg *types.Package) string {
		if pkg == p.pkg {
			return ""
		}
		for _, alias := range p.scope.Names() {
			if obj, ok := p.scope.Lookup(alias).(*types.PkgName); ok && obj.Imported() == pkg {
				if alias == "." {
					return ""
				}
				return alias
			}
		}
		return pkg.Name()
	})
	tv, err := types.Eval(p.files, p.pkg, pos, name)
	if err != nil || !tv.IsType() || !types.Identical(tv.Type, t) {
		return ""
	}
	return name
}

// f(group(x, g())) leaves x unordered with respect to g. Reproduce the
// parameter conversions at the first call boundary, including boxing into
// interfaces. A multi-result call cannot carry a trailing slice expansion.
func (p *planner) group(call *ast.CallExpr, args []*observation) []string {
	if len(args) < 2 || call.Ellipsis.IsValid() || !slices.ContainsFunc(args, needsBinding) {
		return nil
	}
	// The generated declaration uses int for offsets at file scope.
	if _, obj := p.scope.LookupParent("int", token.NoPos); obj != types.Universe.Lookup("int") {
		return nil
	}
	sig, ok := p.info.TypeOf(call.Fun).Underlying().(*types.Signature)
	if !ok || sig.TypeParams().Len() != 0 {
		return nil
	}
	params := sig.Params()
	names := make([]string, len(args))
	for i := range args {
		var t types.Type
		if sig.Variadic() && i >= params.Len()-1 {
			t = params.At(params.Len() - 1).Type().Underlying().(*types.Slice).Elem()
		} else {
			t = params.At(i).Type()
		}
		names[i] = p.typeName(t, call.Pos())
		if names[i] == "" {
			return nil
		}
	}
	return names
}

func needsBinding(o *observation) bool {
	if op, ok := o.expr.(*ast.UnaryExpr); ok && op.Op == token.AND {
		return false
	}
	return o.mode == pending
}

// Generate one private helper per required arity in the temporary file.
// Use a separate position for each parameter so an already recorded result
// or a literal can be passed through without an extra observation.
type helpers struct {
	prefix, qualifier string
	seen              map[int]bool
	source            strings.Builder
}

func (h *helpers) helper(n int) string {
	name := fmt.Sprintf("%s%d", h.prefix, n)
	if h.seen[n] {
		return name
	}
	h.seen[n] = true
	// Keep every local name disjoint from the file's assert import alias.
	prefix := "_"
	if strings.HasPrefix(h.qualifier, prefix) {
		prefix = ""
	}
	var params, positions, values, args []string
	for i := range n {
		index := fmt.Sprint(i)
		typ := prefix + "T" + index
		arg := prefix + "v" + index
		params = append(params, typ)
		positions = append(positions, prefix+"p"+index)
		values = append(values, arg)
		args = append(args, arg+" "+typ)
	}
	result := strings.Join(params, ",")
	rec := prefix + "r"
	fmt.Fprintf(&h.source, "\nfunc %s[%s interface{}](%s *%sRecorder,%s int,%s)(%s){",
		name, result, rec, h.qualifier, strings.Join(positions, ","), strings.Join(args, ","), result)
	for i, pos := range positions {
		fmt.Fprintf(&h.source, "if %s>=0{%sCapture(%s,%s,%s)};", pos, h.qualifier, rec, pos, values[i])
	}
	fmt.Fprintf(&h.source, "return %s}\n", strings.Join(values, ","))
	return name
}
