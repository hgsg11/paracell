package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
	"github.com/hgsg11/paracell/internal/engine/domain/service"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type StartTicketInput struct {
	Issue    string
	Headless bool
}

type StartTicketOutput struct {
	Started bool
}

type StartTicketUseCase struct {
	Cells CellPort
	Fork  ForkCellUseCase
}

func (u StartTicketUseCase) Execute(ctx context.Context, input StartTicketInput) (StartTicketOutput, error) {
	if input.Issue == "" {
		return StartTicketOutput{}, fmt.Errorf("issue is required")
	}
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return StartTicketOutput{}, err
	}
	waiting, ok := ticket.FindIssueTicket(set.Tickets, input.Issue)
	if !ok {
		return StartTicketOutput{}, fmt.Errorf("issue %s is not queued: %w", input.Issue, domain.ErrNotFound)
	}
	if service.IsTicketStartedService(waiting, set.Groups) {
		return StartTicketOutput{}, nil
	}
	if !set.Plans.IsStartable(waiting.ID) {
		return StartTicketOutput{}, rejectWaitingTicket(set, waiting)
	}
	entry, err := queue.FindTicketEntry(set.QueueEntries, waiting.ID)
	if err != nil {
		return StartTicketOutput{}, fmt.Errorf("issue %s: %w", input.Issue, err)
	}
	if _, err := u.Fork.Execute(ctx, ForkCellInput{
		Issue: waiting.Issue, Template: entry.Request.Template, Prefix: entry.Request.Prefix,
		Command: entry.Request.Command, TicketID: waiting.ID, Headless: input.Headless,
	}); err != nil {
		return StartTicketOutput{}, fmt.Errorf("start issue %s: %w", input.Issue, err)
	}
	return StartTicketOutput{Started: true}, nil
}

func rejectWaitingTicket(set CellSet, waiting ticket.DevelopmentTicket) error {
	blockers := set.Plans.Blockers(waiting.ID)
	if len(blockers) == 0 {
		return fmt.Errorf("issue %s has no plan: %w", waiting.Issue, domain.ErrNotFound)
	}
	issues, err := set.ticketIssues(blockers)
	if err != nil {
		return err
	}
	return fmt.Errorf("issue %s cannot start yet: it waits for issues %s: %w", waiting.Issue, strings.Join(issues, ", "), plan.ErrBlocked)
}
