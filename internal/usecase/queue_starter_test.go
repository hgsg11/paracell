package usecase

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// The decision to finish a Cell belongs to service.FinishCommanderCellService;
// the usecase only reads and writes the state around it.
func TestQueueStarterは終了処理の判断をFinishCommanderCellServiceに任せる(t *testing.T) {
	// Arrange
	parsed, err := parser.ParseFile(token.NewFileSet(), "queue_starter.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	selectors := map[string]bool{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if ident, ok := selector.X.(*ast.Ident); ok {
				selectors[ident.Name+"."+selector.Sel.Name] = true
			}
			selectors["."+selector.Sel.Name] = true
		}
		return true
	})

	// Assert
	if !selectors["service.FinishCommanderCellService"] {
		t.Error("queue_starter.go does not call service.FinishCommanderCellService")
	}
	for _, decision := range []string{".Remove", ".WithoutCellGroupReview", ".MarkMerged", ".MarkAbandoned"} {
		if selectors[decision] {
			t.Errorf("queue_starter.go calls %s itself instead of leaving it to the service", decision)
		}
	}
}
