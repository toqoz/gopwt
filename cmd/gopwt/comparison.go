package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Binding the test handle, both operands and all messages in one assignment
// lets Go order the reads relative to calls. Only the comparison moves
// past the messages. Never move a possible panic past a later effect.
type binding uint8

const (
	inline binding = iota
	bindCondition
	bindOperands
)

func (p *planner) binding(call *ast.CallExpr, root *observation, header bool) binding {
	if header {
		return inline
	}
	if p.info.Types[call.Args[0]].IsNil() || call.Ellipsis.IsValid() && p.info.Types[call.Args[len(call.Args)-1]].IsNil() {
		return inline
	}
	if p.prepareOperands(root, len(call.Args) > 2) {
		return bindOperands
	}
	if root.mode == pending {
		return bindCondition
	}
	return inline
}

// Statement and short-circuit bindings use the same conversions and the
// same rules for splitting integer expressions.
func (p *planner) prepareOperands(root *observation, movePastMessages bool) bool {
	x, ok := root.expr.(*ast.BinaryExpr)
	if !ok || x.Op.Precedence() != token.EQL.Precedence() || len(root.children) != 2 {
		return false
	}
	if movePastMessages && p.mayPanic(x) {
		return false
	}
	needed := false
	for i, o := range root.children {
		if o.mode == constantValue {
			continue
		}
		if o.mode == pending {
			if t := p.comparisonTarget(o.expr, root.children[1-i].expr); t != nil {
				o.typeArg = p.typeName(t, o.expr.Pos())
				if o.typeArg == "" {
					return false
				}
			}
		}
		if o.mode == descend {
			return false
		}
		if p.splitInteger(o) || needsBinding(o) {
			needed = true
		}
	}
	return needed
}

// In v == mkInterface(), converting a saved concrete value after the call
// can copy a different v. Keep the conversion in the simultaneous assignment.
func (p *planner) comparisonTarget(expr, other ast.Expr) types.Type {
	t := p.info.TypeOf(expr)
	if dst := p.info.TypeOf(other); isValueInterface(dst) && !isValueInterface(t) {
		return dst
	}
	if p.needsContext(expr) {
		return t // untyped shift or contextual boolean
	}
	return nil
}

// A type parameter has an interface constraint, but its value may be concrete.
func isValueInterface(t types.Type) bool {
	_, param := types.Unalias(t).(*types.TypeParam)
	return !param && types.IsInterface(t)
}

// For n + next() == want, bind n, next() and want together. Rebuild
// only integer operations that cannot panic and need no contextual typing.
// Keep calls, indexing, conversions and other expressions as whole operands.
func (p *planner) splitInteger(o *observation) bool {
	// A typed binding must convert the entire operand in the assignment.
	if o.typeArg != "" {
		return false
	}
	x, ok := o.expr.(*ast.BinaryExpr)
	if !ok || len(o.children) != 2 || o.mode == constantValue || p.mayPanic(x) {
		return false
	}
	typ, ok := p.info.TypeOf(x).Underlying().(*types.Basic)
	if !ok || typ.Info()&types.IsInteger == 0 || p.needsContext(x) {
		return false
	}
	for _, ch := range o.children {
		if p.splitInteger(ch) || needsBinding(ch) {
			o.split = true
		}
	}
	return o.split
}

// Keep source locations for multiline arguments and restore the assertion's
// original line for testing.T.Helper. The empty filename keeps the //line file.
func (e *expression) line(pos token.Pos) string {
	p := e.file.Position(pos)
	return fmt.Sprintf("/*line :%d:%d*/", p.Line, max(1, p.Column))
}

// Copy an argument at its original location, keeping any inner captures.
func (e *expression) argument(arg ast.Expr, o *observation, multiline bool) {
	if multiline {
		e.out.WriteString(e.line(arg.Pos()))
	}
	e.cursor = e.file.Offset(arg.Pos())
	if o != nil {
		e.emit(o)
	}
	e.writeUntil(arg.End())
}

func (e *expression) bind(call *ast.CallExpr, root *observation, kind binding, id, fn, prefix string) {
	var declarations strings.Builder
	var names, messages []string
	multiline := e.file.Line(call.Pos()) != e.file.Line(call.End())
	bind := func(arg ast.Expr, o *observation) string {
		name := fmt.Sprintf("%s_%d", id, len(names))
		if len(names) > 0 {
			e.out.WriteByte(',')
		}
		names = append(names, name)
		if o != nil && o.mode == pending && o.typeArg != "" {
			fmt.Fprintf(&declarations, "var %s %s;", name, o.typeArg)
		}
		e.argument(arg, o, multiline)
		return name
	}
	t := bind(call.Args[0], nil)
	var condition string
	if kind == bindOperands {
		condition = e.boundComparison(root, bind)
	} else {
		condition = bind(call.Args[1], root)
	}
	for _, msg := range call.Args[2:] {
		messages = append(messages, bind(msg, nil))
	}
	rhs := e.out.String()
	e.out.Reset()
	fmt.Fprintf(&e.out, ";%s%s:=%s;", declarations.String(), strings.Join(names, ","), rhs)
	if multiline {
		e.out.WriteString(e.line(call.Pos()))
	}
	fmt.Fprintf(&e.out, "%s%s.%s(%s,%sCapture(%s,%d,%s)", prefix, id, fn, t, e.qualifier, e.name, e.pos(root.expr), condition)
	for _, msg := range messages {
		fmt.Fprintf(&e.out, ",%s", msg)
	}
	if call.Ellipsis.IsValid() {
		e.out.WriteString("...")
	}
	e.out.WriteByte(')')
	if multiline {
		e.out.WriteString(e.line(call.End()))
	}
}

// boundComparison reconstructs the original operator from values saved by
// bind. The caller supplies either assignment variables or function parameters.
func (e *expression) boundComparison(root *observation, bind func(ast.Expr, *observation) string) string {
	var operand func(ast.Expr, *observation) string
	operand = func(arg ast.Expr, o *observation) string {
		if o.split {
			node := o.expr.(*ast.BinaryExpr)
			left := operand(node.X, o.children[0])
			right := operand(node.Y, o.children[1])
			return fmt.Sprintf("%sCapture(%s,%d,%s %s %s)", e.qualifier, e.name, e.pos(node), left, node.Op, right)
		}
		if o.mode == constantValue {
			e.emit(o)
			return "(" + string(e.src[e.file.Offset(arg.Pos()):e.file.Offset(arg.End())]) + ")"
		}
		name := bind(arg, o)
		if o.mode != pending {
			return name
		}
		helper := "Capture"
		if op, ok := o.expr.(*ast.UnaryExpr); ok && op.Op == token.AND {
			helper = "CaptureAddress"
		}
		return fmt.Sprintf("%s%s(%s,%d,%s)", e.qualifier, helper, e.name, e.pos(arg), name)
	}
	x := root.expr.(*ast.BinaryExpr)
	left := operand(x.X, root.children[0])
	right := operand(x.Y, root.children[1])
	return left + " " + x.Op.String() + " " + right
}
