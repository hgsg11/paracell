package workspacefile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"

	"github.com/hgsg11/paracell/internal/engine/domain/plan"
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

func (a FilesystemAdapter) DeclaredPaths(ctx context.Context, issue string) ([]string, []string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if issue == "" || strings.ContainsAny(issue, `/\`) || strings.Contains(issue, "..") {
		return nil, nil, fmt.Errorf("issue %q cannot name a declared paths file: it must not be empty or contain /, \\, or ..", issue)
	}
	file := ".paracell/plans/" + issue + ".paths"
	content, err := os.ReadFile(filepath.Join(a.Root, filepath.FromSlash(file)))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read declared paths %q: %w", file, err)
	}
	return parseDeclaredPaths(file, string(content))
}

const declaredPathsFormat = "one declaration per line, the kind then the path:\n" +
	"  # comment\n" +
	"  modify internal/engine/usecase/start_ticket.go\n" +
	"  create internal/engine/domain/service/new_service.go"

func parseDeclaredPaths(file string, content string) ([]string, []string, error) {
	var modify, create []string
	var errs error
	for index, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, path := line, ""
		if space := strings.IndexFunc(line, unicode.IsSpace); space >= 0 {
			kind, path = line[:space], strings.TrimSpace(line[space:])
		}
		at := fmt.Sprintf("%s:%d", file, index+1)
		switch {
		case kind != "modify" && kind != "create":
			errs = errors.Join(errs, fmt.Errorf("%s: kind %q is not modify or create", at, kind))
		case path == "":
			errs = errors.Join(errs, fmt.Errorf("%s: %s has no path", at, kind))
		case kind == "modify":
			modify = append(modify, path)
		default:
			create = append(create, path)
		}
	}
	if errs != nil {
		return nil, nil, fmt.Errorf("%w\nwrite %s", errs, declaredPathsFormat)
	}
	return modify, create, nil
}
