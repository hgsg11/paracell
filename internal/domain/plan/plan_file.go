package plan

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	modifyKind = "modify"
	createKind = "create"
)

const planFileFormat = "one declaration per line, the kind then the path:\n" +
	"  # comment\n" +
	"  modify internal/usecase/sync_cells.go\n" +
	"  create internal/domain/service/new_service.go"

func NewPlanFilePath(issue string) (WorkspacePath, error) {
	if issue == "" || strings.ContainsAny(issue, `/\`) || strings.Contains(issue, "..") {
		return WorkspacePath{}, fmt.Errorf("issue %q cannot name a plan file: it must not be empty or contain /, \\, or ..", issue)
	}
	path, err := NewWorkspacePath(".paracell/plans/" + issue + ".paths")
	if err != nil {
		return WorkspacePath{}, fmt.Errorf("issue %q cannot name a plan file: %w", issue, err)
	}
	return path, nil
}

func NewDeclaredPlan(ticketID string, file WorkspacePath, content string, exists bool) (Plan, error) {
	if !exists {
		return Plan{}, fmt.Errorf("plan file %s does not exist; write the paths the issue changes there, %s", file.Value, planFileFormat)
	}
	var modify, create []WorkspacePath
	var errs error
	for index, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, value := line, ""
		if space := strings.IndexFunc(line, unicode.IsSpace); space >= 0 {
			kind, value = line[:space], strings.TrimSpace(line[space:])
		}
		at := fmt.Sprintf("%s:%d", file.Value, index+1)
		if kind != modifyKind && kind != createKind {
			errs = errors.Join(errs, fmt.Errorf("%s: kind %q is not modify or create", at, kind))
			continue
		}
		if value == "" {
			errs = errors.Join(errs, fmt.Errorf("%s: %s has no path", at, kind))
			continue
		}
		path, err := NewWorkspacePath(value)
		if err != nil {
			errs = errors.Join(errs, fmt.Errorf("%s: %w", at, err))
			continue
		}
		if kind == modifyKind {
			modify = append(modify, path)
		} else {
			create = append(create, path)
		}
	}
	if errs != nil {
		return Plan{}, fmt.Errorf("%w\nwrite %s", errs, planFileFormat)
	}
	plan, err := NewPlan(ticketID, modify, create)
	if err != nil {
		return Plan{}, fmt.Errorf("%s: %w", file.Value, err)
	}
	return plan, nil
}
