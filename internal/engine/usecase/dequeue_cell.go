package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/service"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type DequeueCellInput struct {
	Issue string
}

type DequeueCellUseCase struct {
	Cells CellPort
}

func (u DequeueCellUseCase) Execute(ctx context.Context, input DequeueCellInput) error {
	if input.Issue == "" {
		return fmt.Errorf("issue is required")
	}
	return u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		queued, ok := ticket.FindIssueTicket(latest.Tickets, input.Issue)
		if !ok {
			return latest, nil
		}
		if service.IsTicketStartedService(queued, latest.Groups) {
			return CellSet{}, fmt.Errorf("issue %s has already started; use paracell done or paracell abandon", input.Issue)
		}
		if err := withdrawTicket(&latest, queued); err != nil {
			return CellSet{}, err
		}
		return latest, nil
	})
}
