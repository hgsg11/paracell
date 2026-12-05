package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/service"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type EnqueueCellInput struct {
	Issue    string
	Title    string
	Template string
	Prefix   string
	Command  string
}

type EnqueueCellOutput struct {
	Ticket    ticket.DevelopmentTicket
	BlockedBy []string
}

type EnqueueCellUseCase struct {
	Config ConfigPort
	Cells  CellPort
	Files  WorkspaceFilePort
	IDs    IDGenerator
}

func (u EnqueueCellUseCase) Execute(ctx context.Context, input EnqueueCellInput) (EnqueueCellOutput, error) {
	if input.Issue == "" {
		return EnqueueCellOutput{}, fmt.Errorf("issue is required")
	}
	ticketID := u.IDs.NewID()
	waiting, err := ticket.NewDevelopmentTicket(ticketID, input.Issue, input.Title)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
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
	file, err := plan.NewPlanFilePath(input.Issue)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	content, exists, err := u.Files.ReadFile(ctx, file)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	declared, err := plan.NewDeclaredPlan(ticketID, file, content, exists)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	request, err := queue.NewForkRequest(input.Template, input.Prefix, input.Command)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	existing, err := u.Files.ExistingPaths(ctx, declared.Paths())
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	entry, err := queue.NewQueueEntry(u.IDs.NewID(), ticketID, request)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	var output EnqueueCellOutput
	if err := u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		if err := service.EnsureTicketUniqueService(latest.Tickets, input.Issue); err != nil {
			return CellSet{}, err
		}
		if err := cell.EnsureCommanderCellUniqueService(latest.Groups, input.Issue, name); err != nil {
			return CellSet{}, err
		}
		if _, err := latest.Plans.Add(declared, existing); err != nil {
			return CellSet{}, fmt.Errorf("issue %s: %w", input.Issue, err)
		}
		latest.QueueEntries = append(latest.QueueEntries, entry)
		latest.Tickets = append(latest.Tickets, waiting)
		blockedBy, err := latest.ticketIssues(latest.Plans.Blockers(ticketID))
		if err != nil {
			return CellSet{}, err
		}
		output = EnqueueCellOutput{Ticket: waiting, BlockedBy: blockedBy}
		return latest, nil
	}); err != nil {
		return EnqueueCellOutput{}, err
	}
	return output, nil
}
