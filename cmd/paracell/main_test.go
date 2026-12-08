package main_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"reflect"
	"sort"
	"strconv"
	"testing"
)

func TestMain_AC4_mainはapp_Runを呼んで終了コードを返すだけで引数の解析や組み立てをしない(t *testing.T) {
	parsed, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	var imports []string
	for _, spec := range parsed.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		imports = append(imports, imported)
	}
	sort.Strings(imports)
	var mainFunc *ast.FuncDecl
	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "main" && fn.Recv == nil {
			mainFunc = fn
		}
	}

	wantImports := []string{"context", "github.com/hgsg11/paracell/internal/app", "os"}
	if !reflect.DeepEqual(imports, wantImports) {
		t.Errorf("imports = %v, want %v", imports, wantImports)
	}
	if len(parsed.Decls) != 2 {
		t.Errorf("main.go declares %d items, want only its import and func main", len(parsed.Decls))
	}
	if mainFunc == nil {
		t.Fatal("main.go does not declare func main")
	}
	if len(mainFunc.Body.List) != 1 {
		t.Fatalf("func main has %d statements, want 1", len(mainFunc.Body.List))
	}
	statement, ok := mainFunc.Body.List[0].(*ast.ExprStmt)
	if !ok {
		t.Fatalf("func main statement is %T, want an expression statement", mainFunc.Body.List[0])
	}
	want := "os.Exit(app.Run(context.Background(), os.Args[1:]))"
	if got := types.ExprString(statement.X); got != want {
		t.Errorf("func main runs %q, want %q", got, want)
	}
}
