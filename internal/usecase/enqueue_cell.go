package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/template"
)

type EnqueueCellInput struct {
	Issue    string
	Template string
	Prefix   string
	Command  string
	Note     *string
}

// EnqueueCellOutput tells the issues of the entries the new one waits for.
// Without any, the next paracell sync starts it.
type EnqueueCellOutput struct {
	Entry     queue.QueueEntry
	BlockedBy []string
}

type EnqueueCellUseCase struct {
	Config ConfigPort
	Cells  CellPort
	Files  WorkspaceFilePort
	Plans  ChangePlanFilePort
	IDs    IDGenerator
}

// Execute reads the declaration of the issue, validates it, and adds it to
// the Queue. It does not start the entry; paracell sync does.
func (u EnqueueCellUseCase) Execute(ctx context.Context, input EnqueueCellInput) (EnqueueCellOutput, error) {
	if input.Issue == "" {
		return EnqueueCellOutput{}, fmt.Errorf("issue is required")
	}
	// Reject what fork would reject at start, before the entry waits.
	cfg, err := u.Config.Load(ctx)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	prefix := input.Prefix
	if prefix == "" {
		prefix = template.FeatPrefix
	}
	if _, err := cfg.BranchPrefix(prefix); err != nil {
		return EnqueueCellOutput{}, err
	}
	name := cell.NewCellName(input.Issue)
	resolved, err := cfg.Resolve(input.Template, template.NewTemplateVars(input.Issue, name.Value, cfg.ProjectName, input.Command))
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	if resolved.Commander == nil {
		return EnqueueCellOutput{}, fmt.Errorf("template %q does not define a CommanderCell", input.Template)
	}
	declaration, err := u.Plans.ReadChangePlan(ctx, input.Issue)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	plan, err := newChangePlan(declaration.Modify, declaration.Create)
	if err != nil {
		return EnqueueCellOutput{}, fmt.Errorf("%s: %w", declaration.Source, err)
	}
	note := ""
	if input.Note != nil {
		if note, err = cell.NormalizeCellNote(*input.Note); err != nil {
			return EnqueueCellOutput{}, err
		}
	}
	request, err := queue.NewForkRequest(input.Template, input.Prefix, input.Command, note, cell.NormalizeCellNote)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	existing, err := u.Files.ExistingPaths(ctx, plan.Paths())
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	entryID := u.IDs.NewID()
	var output EnqueueCellOutput
	if err := u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		if err := cell.EnsureCommanderCellUniqueService(latest.Groups, input.Issue, name); err != nil {
			return CellSet{}, err
		}
		entry, err := latest.Queue.Enqueue(entryID, input.Issue, cell.CellNameOf, plan, request, existing)
		if err != nil {
			return CellSet{}, err
		}
		output = EnqueueCellOutput{Entry: entry}
		for _, blocker := range latest.Queue.Blockers(entry.ID) {
			output.BlockedBy = append(output.BlockedBy, blocker.Issue)
		}
		return latest, nil
	}); err != nil {
		return EnqueueCellOutput{}, err
	}
	return output, nil
}

func newChangePlan(modify []string, create []string) (queue.ChangePlan, error) {
	var errs error
	toPaths := func(values []string) []queue.WorkspacePath {
		paths := make([]queue.WorkspacePath, 0, len(values))
		for _, value := range values {
			path, err := queue.NewWorkspacePath(value)
			if err != nil {
				errs = errors.Join(errs, err)
				continue
			}
			paths = append(paths, path)
		}
		return paths
	}
	modifyPaths, createPaths := toPaths(modify), toPaths(create)
	if errs != nil {
		return queue.ChangePlan{}, errs
	}
	return queue.NewChangePlan(modifyPaths, createPaths)
}
