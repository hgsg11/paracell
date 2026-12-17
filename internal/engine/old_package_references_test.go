package engine_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	movedPackageReference = regexp.MustCompile(`internal/(domain|usecase|adapter|query)\b`)
	movedAppReference     = regexp.MustCompile(`internal/engine/` + `app(\.go)?\b`)
)

func TestEngine_AC2_リポジトリに移動前のパッケージパスへの参照が残っていない(t *testing.T) {
	root := filepath.Join("..", "..")
	skipped := map[string]bool{".git": true, ".paracell": true, ".ticket-to-pr": true, ".worktrees": true, ".code-review-graph": true, "dist": true, "02_project": true}
	localSettings := filepath.Join(root, ".claude", "settings.local.json")
	checkedFiles := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skipped[entry.Name()] || (path != root && fileExists(filepath.Join(path, "go.mod"))) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || path == localSettings {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.IndexByte(content, 0) >= 0 {
			return nil
		}
		checkedFiles++
		for number, line := range strings.Split(string(content), "\n") {
			for _, match := range movedPackageReference.FindAllStringIndex(line, -1) {
				if before := line[:match[0]]; !strings.HasSuffix(before, "engine/") && !strings.HasSuffix(before, "factory/") {
					t.Errorf("%s:%d refers to %s outside internal/engine", path, number+1, line[match[0]:match[1]])
				}
			}
			for _, match := range movedAppReference.FindAllStringSubmatch(line, -1) {
				if match[1] == "" {
					t.Errorf("%s:%d refers to the app package at its old path under internal/engine", path, number+1)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checkedFiles == 0 {
		t.Fatal("no files were checked under the repository root")
	}
}
