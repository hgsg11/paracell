package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type MarkCellMergedInput struct {
	Cell string
}

type MarkCellMergedUseCase struct {
	Cells CellPort
}

func (u MarkCellMergedUseCase) Execute(ctx context.Context, input MarkCellMergedInput) (ticket.DevelopmentTicket, error) {
	return changeCellTicket(ctx, u.Cells, input.Cell, mergeTicket)
}
