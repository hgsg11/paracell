package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type MarkCellInReviewInput struct {
	Cell string
}

type MarkCellInReviewUseCase struct {
	Cells CellPort
}

func (u MarkCellInReviewUseCase) Execute(ctx context.Context, input MarkCellInReviewInput) (ticket.DevelopmentTicket, error) {
	return changeCellTicket(ctx, u.Cells, input.Cell, reviewTicket)
}
