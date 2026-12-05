package workspacefile

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/queue"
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
	var paths []queue.WorkspacePath
	for _, value := range []string{"file.go", "dir/nested.go", "dir", "missing.go", "file.go/child.go", "link.go"} {
		path, err := queue.NewWorkspacePath(value)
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

func TestReadFileは内容をそのまま返しファイルを残す(t *testing.T) {
	// Arrange
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".paracell", "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".paracell", "plans", "1.paths"), []byte("# c\nmodify a.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, _ := queue.NewWorkspacePath(".paracell/plans/1.paths")

	// Act
	content, exists, err := NewFilesystemAdapter(root).ReadFile(context.Background(), path)

	// Assert
	if err != nil || !exists || content != "# c\nmodify a.go\n" {
		t.Fatalf("ReadFile = %q, %v, %v", content, exists, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".paracell", "plans", "1.paths")); err != nil {
		t.Fatalf("file removed: %v", err)
	}
}

func TestReadFileは無いファイルをエラーにせず無いと返し何も作らない(t *testing.T) {
	for _, value := range []string{".paracell/plans/7.paths", "file.go/child.go"} {
		t.Run(value, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "file.go"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			path, _ := queue.NewWorkspacePath(value)

			// Act
			content, exists, err := NewFilesystemAdapter(root).ReadFile(context.Background(), path)

			// Assert
			if err != nil || exists || content != "" {
				t.Fatalf("ReadFile = %q, %v, %v", content, exists, err)
			}
			if _, err := os.Stat(filepath.Join(root, ".paracell")); !os.IsNotExist(err) {
				t.Fatalf(".paracell created: %v", err)
			}
		})
	}
}
