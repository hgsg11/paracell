package usecase

import (
	"context"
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
	file, err := queue.NewChangePlanFile(input.Issue)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	content, exists, err := u.Files.ReadFile(ctx, file.Path)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	plan, err := queue.NewDeclaredChangePlan(file, content, exists)
	if err != nil {
		return EnqueueCellOutput{}, err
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
