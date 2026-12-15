package internal_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"testing"

	"github.com/ToQoz/gopwt/assert"
	. "github.com/ToQoz/gopwt/translator/internal"
)

func TestDeterminantExprOfIsTypeConversion(t *testing.T) {
	var d ast.Expr

	d = DeterminantExprOfIsTypeConversion(MustParseExpr("(string(x))"))
	assert.OK(t, astToCode(d) == "string")

	d = DeterminantExprOfIsTypeConversion(MustParseExpr("*string(x)"))
	assert.OK(t, astToCode(d) == "string")

	d = DeterminantExprOfIsTypeConversion(MustParseExpr("string(x)"))
	assert.OK(t, astToCode(d) == "string")

	d = DeterminantExprOfIsTypeConversion(MustParseExpr("http.Handler(x)"))
	assert.OK(t, astToCode(d) == "Handler")
}

func TestIsTypeConversion(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join("testdata", "is_type_conversion_test", "main.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	config := types.Config{Importer: importer.Default()}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := config.Check("example.org/conversion", fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}

	// fmt.Println(string([]byte(hello())))
	expr := f.Decls[1].(*ast.FuncDecl).Body.List[0].(*ast.ExprStmt).X

	fmtPrintln := expr.(*ast.CallExpr)
	assert.OK(t, IsTypeConversion(info, fmtPrintln) == false, "fmt.Println(x) is NOT type conversion")
	stringConv := fmtPrintln.Args[0].(*ast.CallExpr)
	assert.OK(t, IsTypeConversion(info, stringConv) == true, "string(x) is type conversion")
	bytesConv := stringConv.Args[0].(*ast.CallExpr)
	assert.OK(t, IsTypeConversion(info, bytesConv) == true, "[]byte(x) is type conversion")

	// fmt.Println(http.Handler(nil))
	expr = f.Decls[1].(*ast.FuncDecl).Body.List[1].(*ast.ExprStmt).X
	httpHandlerConv := expr.(*ast.CallExpr).Args[0].(*ast.CallExpr)
	assert.OK(t, IsTypeConversion(info, httpHandlerConv) == true, "http.Handler(x) is type conversion")
}
