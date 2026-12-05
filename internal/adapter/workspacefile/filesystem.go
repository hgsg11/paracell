package workspacefile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/hgsg11/paracell/internal/domain/plan"
)

// FilesystemAdapter checks workspace paths on disk. Paths are relative to Root,
// the workspace.
type FilesystemAdapter struct {
	Root string
}

func NewFilesystemAdapter(root string) FilesystemAdapter { return FilesystemAdapter{Root: root} }

func (a FilesystemAdapter) ExistingPaths(ctx context.Context, paths []plan.WorkspacePath) (plan.ExistingPaths, error) {
	var existing []plan.WorkspacePath
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return plan.ExistingPaths{}, err
		}
		info, err := os.Lstat(filepath.Join(a.Root, filepath.FromSlash(path.Value)))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return plan.ExistingPaths{}, fmt.Errorf("check workspace path %q: %w", path.Value, err)
		}
		if info.IsDir() {
			continue
		}
		existing = append(existing, path)
	}
	return plan.NewExistingPaths(existing), nil
}

func (a FilesystemAdapter) ReadFile(ctx context.Context, path plan.WorkspacePath) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	content, err := os.ReadFile(filepath.Join(a.Root, filepath.FromSlash(path.Value)))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read workspace file %q: %w", path.Value, err)
	}
	return string(content), true, nil
}
