package main

import (
	"fmt"
	"go/ast"
	"go/types"
)

type branchComparison struct {
	result string
	params []string
}

// Only the comparison directly consumed by && or || has its own evaluation
// boundary. Hoisting either operand out of it could defeat short-circuiting.
func (p *planner) logicalOperand(expr ast.Expr, conditional bool) *observation {
	o := p.plan(expr, p.lastEffect(expr), conditional)
	if o.mode != captureValue || !p.prepareOperands(o, false) {
		return o
	}

	// A function literal needs explicit types. If any is hidden at the call
	// site, keep the original comparison with the ordinary inline captures.
	pos := o.expr.Pos()
	b := &branchComparison{result: p.typeName(types.Default(p.info.TypeOf(o.expr)), pos)}
	var parameter func(*observation) bool
	parameter = func(arg *observation) bool {
		if arg.split {
			return parameter(arg.children[0]) && parameter(arg.children[1])
		}
		if arg.mode == constantValue {
			return true
		}
		name := arg.typeArg
		if name == "" {
			name = p.typeName(p.info.TypeOf(arg.expr), pos)
		}
		b.params = append(b.params, name)
		return name != ""
	}
	if b.result != "" && parameter(o.children[0]) && parameter(o.children[1]) {
		o.branch = b
	}
	return o
}

// Keep user calls (including recover) in the caller. Only saved values and
// the original operators appear inside the immediately invoked function.
func (e *expression) emitBranch(o *observation) {
	type argument struct {
		expr  ast.Expr
		value *observation
	}
	var args []argument
	e.out.WriteString("func(")
	comparison := e.boundComparison(o, func(expr ast.Expr, value *observation) string {
		if len(args) > 0 {
			e.out.WriteByte(',')
		}
		name := fmt.Sprintf("%sv%d", e.helpers.prefix, len(args))
		fmt.Fprintf(&e.out, "%s %s", name, o.branch.params[len(args)])
		args = append(args, argument{expr, value})
		return name
	})
	fmt.Fprintf(&e.out, ") %s{return %s}(", o.branch.result, comparison)
	multiline := e.file.Line(o.expr.Pos()) != e.file.Line(o.expr.End())
	for i, arg := range args {
		if i > 0 {
			e.out.WriteByte(',')
		}
		e.argument(arg.expr, arg.value, multiline)
	}
	e.out.WriteByte(')')
	e.cursor = e.file.Offset(o.expr.End())
	if multiline {
		e.out.WriteString(e.line(o.expr.End()))
	}
}
