package planfile

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writePlanFile(t *testing.T, root string, issue string, content string) {
	t.Helper()
	dir := filepath.Join(root, ".paracell", "plans")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, issue+".paths"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Blank lines and comments are skipped; kind and path split on any spaces.
func TestReadChangePlanは空行とコメント行を無視して種類ごとにパスを返す(t *testing.T) {
	// Arrange
	root := t.TempDir()
	writePlanFile(t, root, "178", "# #178 の宣言\n\nmodify internal/usecase/sync_cells.go\n  # indented comment\n\t\ncreate \t internal/domain/new.go\r\nmodify  b.go\n")

	// Act
	declaration, err := NewFilesystemAdapter(root).ReadChangePlan(context.Background(), "178")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if declaration.Source != ".paracell/plans/178.paths" ||
		!reflect.DeepEqual(declaration.Modify, []string{"internal/usecase/sync_cells.go", "b.go"}) ||
		!reflect.DeepEqual(declaration.Create, []string{"internal/domain/new.go"}) {
		t.Fatalf("declaration = %#v", declaration)
	}
}

// A file with only comments and blank lines is not a format error; the
// usecase rejects the empty declaration and names the file through Source.
func TestReadChangePlanはコメントと空行だけのファイルで空の宣言とSourceを返す(t *testing.T) {
	// Arrange
	root := t.TempDir()
	writePlanFile(t, root, "9", "# only a comment\n\n")

	// Act
	declaration, err := NewFilesystemAdapter(root).ReadChangePlan(context.Background(), "9")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if declaration.Source != ".paracell/plans/9.paths" || len(declaration.Modify) != 0 || len(declaration.Create) != 0 {
		t.Fatalf("declaration = %#v", declaration)
	}
}

// Reading leaves the file in place.
func TestReadChangePlanは宣言ファイルを消さない(t *testing.T) {
	// Arrange
	root := t.TempDir()
	writePlanFile(t, root, "1", "modify a.go\n")

	// Act
	if _, err := NewFilesystemAdapter(root).ReadChangePlan(context.Background(), "1"); err != nil {
		t.Fatal(err)
	}

	// Assert
	if _, err := os.Stat(filepath.Join(root, ".paracell", "plans", "1.paths")); err != nil {
		t.Fatalf("declaration file removed: %v", err)
	}
}

// The error tells where to write and how.
func TestReadChangePlanは宣言ファイルがなければ書くべきパスと書式を含むエラーにする(t *testing.T) {
	// Arrange
	root := t.TempDir()

	// Act
	_, err := NewFilesystemAdapter(root).ReadChangePlan(context.Background(), "7")

	// Assert
	if err == nil || !strings.Contains(err.Error(), ".paracell/plans/7.paths") || !strings.Contains(err.Error(), "modify internal/") || !strings.Contains(err.Error(), "create internal/") {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".paracell", "plans")); !os.IsNotExist(statErr) {
		t.Fatalf("plans directory created: %v", statErr)
	}
}

// Every malformed line is reported with the file path and line number,
// and nothing is returned.
func TestReadChangePlanは書式の誤りをファイルのパスと行番号つきのエラーにし何も返さない(t *testing.T) {
	// Arrange
	root := t.TempDir()
	writePlanFile(t, root, "1", "modify a.go\nb.go\nrename c.go\ncreate\n# fine\nmodify   \n")

	// Act
	declaration, err := NewFilesystemAdapter(root).ReadChangePlan(context.Background(), "1")

	// Assert
	if err == nil {
		t.Fatal("malformed file accepted")
	}
	for _, want := range []string{
		`.paracell/plans/1.paths:2: kind "b.go"`,
		`.paracell/plans/1.paths:3: kind "rename"`,
		`.paracell/plans/1.paths:4: create has no path`,
		`.paracell/plans/1.paths:6: modify has no path`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "1.paths:1:") {
		t.Fatalf("valid line reported: %v", err)
	}
	if declaration.Source != "" || declaration.Modify != nil || declaration.Create != nil {
		t.Fatalf("declaration = %#v", declaration)
	}
}

func TestReadChangePlanはファイル名にできないissueを拒否する(t *testing.T) {
	for _, issue := range []string{"a/b", `a\b`, "..", "x..y"} {
		t.Run(issue, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			writePlanFile(t, root, "ok", "modify a.go\n")

			// Act
			_, err := NewFilesystemAdapter(root).ReadChangePlan(context.Background(), issue)

			// Assert
			if err == nil || !strings.Contains(err.Error(), "cannot name a change plan file") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
