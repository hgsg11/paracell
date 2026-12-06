package workspacefile

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/plan"
)

func TestExistingPathsはファイルだけをあるとしディレクトリと無いパスを除く(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"file.go", "dir/nested.go"} {
		if err := os.WriteFile(filepath.Join(root, file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("missing-target", filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	var paths []plan.WorkspacePath
	for _, value := range []string{"file.go", "dir/nested.go", "dir", "missing.go", "file.go/child.go", "link.go"} {
		path, err := plan.NewWorkspacePath(value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	existing, err := NewFilesystemAdapter(root).ExistingPaths(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"file.go": true, "dir/nested.go": true, "dir": false, "missing.go": false, "file.go/child.go": false, "link.go": true}
	for _, path := range paths {
		if existing.Contains(path) != want[path.Value] {
			t.Fatalf("Contains(%q) = %v, want %v", path.Value, existing.Contains(path), want[path.Value])
		}
	}
}

func writeDeclaredPaths(t *testing.T, root string, issue string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".paracell", "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".paracell", "plans", issue+".paths"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDeclaredPathsは空行とコメント行を無視して種類ごとにパスを検証せず返しファイルを残す(t *testing.T) {
	root := t.TempDir()
	writeDeclaredPaths(t, root, "1", "# c\n\nmodify a.go\n  create   /abs.go  \nmodify ../b.go\n")

	modify, create, err := NewFilesystemAdapter(root).DeclaredPaths(context.Background(), "1")

	if err != nil || !reflect.DeepEqual(modify, []string{"a.go", "../b.go"}) || !reflect.DeepEqual(create, []string{"/abs.go"}) {
		t.Fatalf("DeclaredPaths = %#v, %#v, %v", modify, create, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".paracell", "plans", "1.paths")); err != nil {
		t.Fatalf("file removed: %v", err)
	}
}

func TestDeclaredPathsは宣言ファイルがなければエラーにせず空を返し何も作らない(t *testing.T) {
	root := t.TempDir()

	modify, create, err := NewFilesystemAdapter(root).DeclaredPaths(context.Background(), "7")

	if err != nil || modify != nil || create != nil {
		t.Fatalf("DeclaredPaths = %#v, %#v, %v", modify, create, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".paracell")); !os.IsNotExist(err) {
		t.Fatalf(".paracell created: %v", err)
	}
}

func TestDeclaredPathsは読めない行をすべてファイルのパスと行番号と書式つきのエラーにする(t *testing.T) {
	root := t.TempDir()
	writeDeclaredPaths(t, root, "1", "modify a.go\nrename b.go\ncreate\n")

	modify, create, err := NewFilesystemAdapter(root).DeclaredPaths(context.Background(), "1")

	if err == nil || modify != nil || create != nil {
		t.Fatalf("DeclaredPaths = %#v, %#v, %v", modify, create, err)
	}
	for _, want := range []string{`.paracell/plans/1.paths:2: kind "rename"`, ".paracell/plans/1.paths:3: create has no path", "modify internal/engine/usecase/start_ticket.go"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}

func TestDeclaredPathsはファイル名にできないissueをワークスペースの外を読まずに拒否する(t *testing.T) {
	root := t.TempDir()
	for _, issue := range []string{"", "a/b", `a\b`, "..", "x..y"} {
		modify, create, err := NewFilesystemAdapter(root).DeclaredPaths(context.Background(), issue)

		if err == nil || modify != nil || create != nil {
			t.Fatalf("DeclaredPaths(%q) = %#v, %#v, %v", issue, modify, create, err)
		}
	}
}
