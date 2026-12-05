package queue

import (
	"reflect"
	"strings"
	"testing"
)

func mustChangePlanFilePath(t *testing.T, issue string) WorkspacePath {
	t.Helper()
	file, err := NewChangePlanFilePath(issue)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func pathValues(paths []WorkspacePath) []string {
	var values []string
	for _, p := range paths {
		values = append(values, p.Value)
	}
	return values
}

func TestNewChangePlanFilePathはissueの宣言ファイルをplansに置く(t *testing.T) {
	// Act
	file, err := NewChangePlanFilePath("178")

	// Assert
	if err != nil || file.Value != ".paracell/plans/178.paths" {
		t.Fatalf("NewChangePlanFilePath = %#v, %v", file, err)
	}
}

func TestNewChangePlanFilePathはファイル名にできないissueを拒否する(t *testing.T) {
	for _, issue := range []string{"", "a/b", `a\b`, "..", "x..y"} {
		t.Run(issue, func(t *testing.T) {
			// Act
			_, err := NewChangePlanFilePath(issue)

			// Assert
			if err == nil || !strings.Contains(err.Error(), "cannot name a change plan file") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

// Blank lines and comments are skipped; kind and path split on any spaces.
func TestNewDeclaredChangePlanは空行とコメント行を無視して種類ごとにパスを読む(t *testing.T) {
	// Arrange
	file := mustChangePlanFilePath(t, "178")
	content := "# #178 の宣言\n\nmodify internal/usecase/sync_cells.go\n  # indented comment\n\t\ncreate \t internal/domain/new.go\r\nmodify  b.go\n"

	// Act
	plan, err := NewDeclaredChangePlan(file, content, true)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pathValues(plan.Modify), []string{"internal/usecase/sync_cells.go", "b.go"}) ||
		!reflect.DeepEqual(pathValues(plan.Create), []string{"internal/domain/new.go"}) {
		t.Fatalf("plan = %#v", plan)
	}
}

// The error tells where to write and how.
func TestNewDeclaredChangePlanは宣言ファイルがなければ書くべきパスと書式を含むエラーにする(t *testing.T) {
	// Act
	_, err := NewDeclaredChangePlan(mustChangePlanFilePath(t, "7"), "", false)

	// Assert
	if err == nil || !strings.Contains(err.Error(), ".paracell/plans/7.paths") || !strings.Contains(err.Error(), "modify internal/") || !strings.Contains(err.Error(), "create internal/") {
		t.Fatalf("error = %v", err)
	}
}

// Every malformed line, including an invalid path, is reported with the file
// path and line number, and no plan is built.
func TestNewDeclaredChangePlanは書式の誤りをファイルのパスと行番号つきのエラーにする(t *testing.T) {
	// Arrange
	content := "modify a.go\nb.go\nrename c.go\ncreate\n# fine\nmodify   \ncreate /abs.go\n"

	// Act
	plan, err := NewDeclaredChangePlan(mustChangePlanFilePath(t, "1"), content, true)

	// Assert
	if err == nil {
		t.Fatal("malformed file accepted")
	}
	for _, want := range []string{
		`.paracell/plans/1.paths:2: kind "b.go"`,
		`.paracell/plans/1.paths:3: kind "rename"`,
		`.paracell/plans/1.paths:4: create has no path`,
		`.paracell/plans/1.paths:6: modify has no path`,
		`.paracell/plans/1.paths:7: workspace path "/abs.go"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "1.paths:1:") {
		t.Fatalf("valid line reported: %v", err)
	}
	if plan.Modify != nil || plan.Create != nil {
		t.Fatalf("plan = %#v", plan)
	}
}

// A file with only comments and blank lines declares nothing, which
// NewChangePlan rejects; the error names the file.
func TestNewDeclaredChangePlanは宣言のないファイルをファイルのパスつきで拒否する(t *testing.T) {
	// Act
	_, err := NewDeclaredChangePlan(mustChangePlanFilePath(t, "9"), "# only a comment\n\n", true)

	// Assert
	if err == nil || !strings.HasPrefix(err.Error(), ".paracell/plans/9.paths: ") {
		t.Fatalf("error = %v", err)
	}
}
