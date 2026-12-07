package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/service"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type AbandonTicketInput struct {
	Issue string
}

type AbandonTicketUseCase struct {
	Cells CellPort
}

func (u AbandonTicketUseCase) Execute(ctx context.Context, input AbandonTicketInput) error {
	if input.Issue == "" {
		return fmt.Errorf("issue is required")
	}
	return u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		started, ok := ticket.FindIssueTicket(latest.Tickets, input.Issue)
		if !ok {
			return latest, nil
		}
		if !service.IsTicketStartedService(started, latest.Groups) {
			return CellSet{}, fmt.Errorf("issue %s has not started; use paracell dequeue", input.Issue)
		}
		if err := withdrawTicket(&latest, started); err != nil {
			return CellSet{}, err
		}
		return latest, nil
	})
}
