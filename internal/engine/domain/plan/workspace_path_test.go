package plan

import (
	"testing"
)

func TestNewWorkspacePathはワークスペースからの相対パスに正規化する(t *testing.T) {
	cases := map[string]string{
		"internal/engine/domain/queue.go":    "internal/engine/domain/queue.go",
		"./README.md":                        "README.md",
		"internal/engine//domain/../app.go":  "internal/engine/app.go",
		`internal\engine\adapter\state.go`:   "internal/engine/adapter/state.go",
		"docs/日本語.md":                        "docs/日本語.md",
		"internal/engine/./domain/./cell.go": "internal/engine/domain/cell.go",
	}
	for input, want := range cases {
		got, err := NewWorkspacePath(input)
		if err != nil {
			t.Fatalf("NewWorkspacePath(%q): %v", input, err)
		}
		if got.Value != want {
			t.Fatalf("NewWorkspacePath(%q) = %q, want %q", input, got.Value, want)
		}
	}
}

func TestNewWorkspacePathは形式の誤ったパスを拒否する(t *testing.T) {
	for _, input := range []string{
		"", "  ", "/etc/passwd", `C:\work\a.go`, "../outside.go", "a/../../outside.go", "..", ".",
		"internal/", "internal/engine/domain/", "*.go", "internal/**/a.go", "a?.go", "[ab].go", "{a,b}.go",
	} {
		if _, err := NewWorkspacePath(input); err == nil {
			t.Fatalf("NewWorkspacePath(%q) accepted", input)
		}
	}
}

func TestExistingPathsは与えたパスだけを含む(t *testing.T) {
	a, b := mustPath(t, "a.go"), mustPath(t, "b.go")
	existing := NewExistingPaths([]WorkspacePath{a})
	if !existing.Contains(a) || existing.Contains(b) {
		t.Fatalf("existing = %#v", existing)
	}
	if (ExistingPaths{}).Contains(a) {
		t.Fatal("zero ExistingPaths contains a path")
	}
}

func mustPath(t *testing.T, value string) WorkspacePath {
	t.Helper()
	path, err := NewWorkspacePath(value)
	if err != nil {
		t.Fatal(err)
	}
	return path
}
