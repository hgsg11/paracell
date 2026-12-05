package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type MarkCellInProgressInput struct {
	Cell string
}

type MarkCellInProgressUseCase struct {
	Cells CellPort
}

func (u MarkCellInProgressUseCase) Execute(ctx context.Context, input MarkCellInProgressInput) (ticket.DevelopmentTicket, error) {
	return changeCellTicket(ctx, u.Cells, input.Cell, implementTicket)
}
