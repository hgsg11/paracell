package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type MarkCellAbandonedInput struct {
	Cell string
}

type MarkCellAbandonedUseCase struct {
	Cells CellPort
}

func (u MarkCellAbandonedUseCase) Execute(ctx context.Context, input MarkCellAbandonedInput) (ticket.DevelopmentTicket, error) {
	return changeCellTicket(ctx, u.Cells, input.Cell, excludeTicket)
}
