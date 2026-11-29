package planfile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/hgsg11/paracell/internal/usecase"
)

const (
	modifyKind = "modify"
	createKind = "create"
)

// formatExample shows the declaration file format in the errors that ask the
// user to write or fix one.
const formatExample = "one declaration per line, the kind then the path:\n" +
	"  # comment\n" +
	"  modify internal/usecase/sync_cells.go\n" +
	"  create internal/domain/service/new_service.go"

// FilesystemAdapter reads the change plan declared for an issue from
// .paracell/plans/<issue>.paths under Root, the workspace. It never creates
// or removes the file.
type FilesystemAdapter struct {
	Root string
}

func NewFilesystemAdapter(root string) FilesystemAdapter { return FilesystemAdapter{Root: root} }

// ReadChangePlan parses the declaration file of the issue. Blank lines and
// lines starting with "#" are skipped. A line with a missing or unknown kind,
// or without a path, fails the whole file with its path and line number.
func (a FilesystemAdapter) ReadChangePlan(ctx context.Context, issue string) (usecase.ChangePlanDeclaration, error) {
	if err := ctx.Err(); err != nil {
		return usecase.ChangePlanDeclaration{}, err
	}
	if strings.ContainsAny(issue, `/\`) || strings.Contains(issue, "..") {
		return usecase.ChangePlanDeclaration{}, fmt.Errorf("issue %q cannot name a change plan file: it must not contain /, \\, or ..", issue)
	}
	relative := ".paracell/plans/" + issue + ".paths"
	content, err := os.ReadFile(filepath.Join(a.Root, ".paracell", "plans", issue+".paths"))
	if errors.Is(err, fs.ErrNotExist) {
		return usecase.ChangePlanDeclaration{}, fmt.Errorf("change plan file %s does not exist; write the paths the issue changes there, %s", relative, formatExample)
	}
	if err != nil {
		return usecase.ChangePlanDeclaration{}, fmt.Errorf("read change plan file %s: %w", relative, err)
	}
	declaration := usecase.ChangePlanDeclaration{Source: relative}
	var errs error
	for index, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, path := line, ""
		if space := strings.IndexFunc(line, unicode.IsSpace); space >= 0 {
			kind, path = line[:space], strings.TrimSpace(line[space:])
		}
		switch {
		case kind != modifyKind && kind != createKind:
			errs = errors.Join(errs, fmt.Errorf("%s:%d: kind %q is not modify or create", relative, index+1, kind))
		case path == "":
			errs = errors.Join(errs, fmt.Errorf("%s:%d: %s has no path", relative, index+1, kind))
		case kind == modifyKind:
			declaration.Modify = append(declaration.Modify, path)
		default:
			declaration.Create = append(declaration.Create, path)
		}
	}
	if errs != nil {
		return usecase.ChangePlanDeclaration{}, fmt.Errorf("%w\nwrite %s", errs, formatExample)
	}
	return declaration, nil
}
