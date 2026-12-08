package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
	"github.com/hgsg11/paracell/internal/engine/domain/service"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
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
	resolved, err := cfg.Resolve(input.Template, template.NewTemplateVars(input.Issue, name, cfg.ProjectName, input.Command))
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	if resolved.Commander == nil {
		return EnqueueCellOutput{}, fmt.Errorf("template %q does not define a CommanderCell", input.Template)
	}
	modify, create, err := u.Files.DeclaredPaths(ctx, waiting.Issue)
	if err != nil {
		return EnqueueCellOutput{}, err
	}
	declared, err := plan.NewPlan(ticketID, modify, create)
	if err != nil {
		return EnqueueCellOutput{}, fmt.Errorf("declared paths of issue %s: %w", waiting.Issue, err)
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
		queued, ok, err := service.FindSameQueuedTicketService(latest.Tickets, latest.Plans, latest.QueueEntries, waiting, declared, request)
		if err != nil {
			return CellSet{}, fmt.Errorf("issue %s: %w", waiting.Issue, err)
		}
		if !ok {
			if err := addTicket(&latest, waiting, name, declared, existing, entry); err != nil {
				return CellSet{}, err
			}
			queued = waiting
		}
		blockedBy, err := latest.ticketIssues(latest.Plans.Blockers(queued.ID))
		if err != nil {
			return CellSet{}, err
		}
		output = EnqueueCellOutput{Ticket: queued, BlockedBy: blockedBy}
		return latest, nil
	}); err != nil {
		return EnqueueCellOutput{}, err
	}
	return output, nil
}

func addTicket(set *CellSet, waiting ticket.DevelopmentTicket, name string, declared plan.Plan, existing plan.ExistingPaths, entry queue.QueueEntry) error {
	if err := service.EnsureTicketUniqueService(set.Tickets, waiting.Issue); err != nil {
		return err
	}
	if err := cell.EnsureCommanderCellUniqueService(set.Groups, waiting.Issue, name); err != nil {
		return err
	}
	if _, err := set.Plans.Add(declared, existing); err != nil {
		return fmt.Errorf("issue %s: %w", waiting.Issue, err)
	}
	set.QueueEntries = append(set.QueueEntries, entry)
	set.Tickets = append(set.Tickets, waiting)
	return nil
}
