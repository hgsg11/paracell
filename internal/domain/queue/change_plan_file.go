package queue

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

// changePlanFileFormat shows the declaration format in the errors that ask
// the user to write or fix a change plan file.
const changePlanFileFormat = "one declaration per line, the kind then the path:\n" +
	"  # comment\n" +
	"  modify internal/usecase/sync_cells.go\n" +
	"  create internal/domain/service/new_service.go"

// NewChangePlanFilePath returns the file in the workspace where issue
// declares the paths it will change: .paracell/plans/<issue>.paths. An issue
// that cannot be a file name, empty or containing /, \ or .., is an error.
func NewChangePlanFilePath(issue string) (WorkspacePath, error) {
	if issue == "" || strings.ContainsAny(issue, `/\`) || strings.Contains(issue, "..") {
		return WorkspacePath{}, fmt.Errorf("issue %q cannot name a change plan file: it must not be empty or contain /, \\, or ..", issue)
	}
	path, err := NewWorkspacePath(".paracell/plans/" + issue + ".paths")
	if err != nil {
		return WorkspacePath{}, fmt.Errorf("issue %q cannot name a change plan file: %w", issue, err)
	}
	return path, nil
}

// NewDeclaredChangePlan builds the ChangePlan declared in file, given the
// content read from it and whether it exists. A queued issue must declare
// its plan in the file, so a missing file is an error. Blank lines and lines
// starting with "#" are skipped; every other line is a kind, modify or
// create, then a path. Every malformed line is reported with its line
// number, and the plan then follows the NewChangePlan rules.
func NewDeclaredChangePlan(file WorkspacePath, content string, exists bool) (ChangePlan, error) {
	if !exists {
		return ChangePlan{}, fmt.Errorf("change plan file %s does not exist; write the paths the issue changes there, %s", file.Value, changePlanFileFormat)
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
		return ChangePlan{}, fmt.Errorf("%w\nwrite %s", errs, changePlanFileFormat)
	}
	plan, err := NewChangePlan(modify, create)
	if err != nil {
		return ChangePlan{}, fmt.Errorf("%s: %w", file.Value, err)
	}
	return plan, nil
}
