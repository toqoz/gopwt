package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

type edit struct {
	start, end int
	text       string
}

// rewrite edits byte ranges in the original file. The AST is read-only.
func (p *planner) rewrite(file *token.File, root *ast.File, src []byte) []byte {
	info := p.info
	name := "__gopwt"
	for bytes.Contains(src, []byte(name)) || info.Scopes[root].Parent().Lookup(name+"Pkg") != nil {
		name += "_"
	}
	h := &helpers{prefix: fmt.Sprintf("%sArgs%d_", name, file.Base()), seen: make(map[int]bool)}
	var edits []edit
	aliases := p.assertionAliases(root)
	storage := make(map[*ast.BlockStmt]bool)
	extraImport, dot := false, false
	ast.PreorderStack(root, nil, func(n ast.Node, stack []ast.Node) bool {
		var call *ast.CallExpr
		delayed, header := false, false
		switch s := n.(type) {
		case *ast.GoStmt:
			call, delayed = s.Call, true
		case *ast.DeferStmt:
			call, delayed = s.Call, true
		case *ast.ExprStmt:
			call, _ = ast.Unparen(s.X).(*ast.CallExpr)
			switch stack[len(stack)-1].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt:
			default:
				header = true
			}
		default:
			return true
		}
		if call == nil || len(call.Args) < 2 {
			return true
		}
		fun := ast.Unparen(call.Fun)
		fn := function(info, fun)
		alias := ""
		if id, ok := fun.(*ast.Ident); ok && fn == nil {
			fn = aliases[info.Uses[id]]
			if fn != nil {
				alias = id.Name
			}
		}
		if !isAssertion(fn) {
			return true
		}
		qualifier := name + "Pkg."
		if sel, ok := fun.(*ast.SelectorExpr); ok {
			qualifier = sel.X.(*ast.Ident).Name + "."
		} else {
			// A local alias may be called where its original import is shadowed.
			extraImport = true
			dot = dot || alias == ""
		}

		h.qualifier = qualifier
		start, end := file.Offset(call.Pos()), file.Offset(call.End())
		var out strings.Builder
		if !header {
			out.WriteByte('{')
		}
		if delayed {
			// Each go or defer may outlive the next assertion, even in a loop.
			fmt.Fprintf(&out, "var %s %sRecorder;", name, qualifier)
		} else if body := enclosingBody(stack); !storage[body] {
			// Start resets the recorder. Reuse one stack slot per function
			// invocation, including in headers that allow only a simple statement.
			storage[body] = true
			at := file.Offset(body.Lbrace) + 1
			edits = append(edits, edit{at, at, fmt.Sprintf("var %s %sRecorder;", name, qualifier)})
		}
		loc, prefix := "", ""
		if delayed {
			// Evaluate the receiver and arguments in the calling goroutine.
			prefix = string(src[file.Offset(n.Pos()):start])
			loc = fmt.Sprintf("%s:%d", filepath.Base(file.Name()), file.Line(n.Pos()))
		}
		e := expression{
			file: file, info: info, helpers: h, src: src,
			start: start, cursor: file.Offset(call.Fun.End()),
			name: "&" + name, qualifier: qualifier,
		}
		o := p.plan(call.Args[1], p.lastEffect(call.Args[1:]...), false)
		e.comparisons(call.Args[1], token.ILLEGAL, nil)
		if kind := p.binding(call, o, header); kind != inline {
			e.bind(call, o, kind, name, fn.Name(), prefix)
		} else {
			out.WriteString(prefix)
			fmt.Fprintf(&e.out, ".%s", fn.Name())
			e.emit(o)
			e.writeUntil(call.End())
		}
		fmt.Fprintf(&out, "%s.Start(%q,%q", name, string(src[start:end]), loc)
		if alias != "" {
			fmt.Fprintf(&out, ",%s", alias)
		}
		out.WriteByte(')')
		out.Write(e.setup.Bytes())
		out.Write(e.out.Bytes())
		if !header {
			out.WriteByte('}')
		}
		// Preserve line numbers even for a parenthesized statement split across lines.
		before, after := file.Offset(n.Pos()), file.Offset(n.End())
		if !delayed {
			pad := bytes.Count(src[before:start], []byte("\n")) + bytes.Count(src[end:after], []byte("\n"))
			out.WriteString(strings.Repeat("\n", pad))
		}
		edits = append(edits, edit{before, after, out.String()})
		return false
	})
	if len(edits) == 0 {
		return nil
	}
	if extraImport {
		// Generated helpers must not resolve to local variables.
		at := file.Offset(root.Name.End())
		edits = append(edits, edit{at, at, fmt.Sprintf(";import %sPkg %q", name, assertPath)})
		if dot {
			edits = append(edits, edit{len(src), len(src), "\nvar _ = OK\n"})
		}
	}
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start == edits[j].start {
			return edits[i].end < edits[j].end
		}
		return edits[i].start < edits[j].start
	})
	var out bytes.Buffer
	fmt.Fprintf(&out, "//line %s:1\n", file.Name())
	// A UTF-8 BOM is only valid at byte zero. Drop it after calculating
	// offsets against the original source, before copying the first span.
	cursor := 0
	if bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		cursor = 3
	}
	for _, edit := range edits {
		out.Write(src[cursor:edit.start])
		out.WriteString(edit.text)
		cursor = edit.end
	}
	out.Write(src[cursor:])
	out.WriteString(h.source.String())
	return out.Bytes()
}

func enclosingBody(stack []ast.Node) *ast.BlockStmt {
	for i := len(stack) - 1; i >= 0; i-- {
		switch f := stack[i].(type) {
		case *ast.FuncDecl:
			return f.Body
		case *ast.FuncLit:
			return f.Body
		}
	}
	panic("statement outside function")
}

// function resolves package functions, excluding methods and shadowed imports.
func function(info *types.Info, expr ast.Expr) *types.Func {
	var id *ast.Ident
	switch x := ast.Unparen(expr).(type) {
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
