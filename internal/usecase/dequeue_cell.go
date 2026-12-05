package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type DequeueCellInput struct {
	Issue string
}

type DequeueCellUseCase struct {
	Cells CellPort
}

func (u DequeueCellUseCase) Execute(ctx context.Context, input DequeueCellInput) (ticket.DevelopmentTicket, error) {
	var excluded ticket.DevelopmentTicket
	if err := u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		waiting, ok := latest.openTicket(input.Issue)
		if !ok {
			return CellSet{}, fmt.Errorf("open ticket for issue %q not found", input.Issue)
		}
		if waiting.Status != ticket.Waiting {
			return CellSet{}, fmt.Errorf("issue %q is already %s; use paracell merged or paracell abandon", input.Issue, waiting.Status)
		}
		var err error
		if excluded, err = excludeTicket(&latest, waiting); err != nil {
			return CellSet{}, err
		}
		return latest, nil
	}); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	return excluded, nil
}
