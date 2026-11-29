package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/cell"
)

type MarkCellInProgressInput struct {
	Cell string
}

type MarkCellInProgressUseCase struct {
	Cells CellPort
}

// Execute moves the resolved Cell back to in progress. It fails unless the Cell is in review.
func (u MarkCellInProgressUseCase) Execute(ctx context.Context, input MarkCellInProgressInput) (cell.CommanderCell, error) {
	commander, _, err := updateCommander(ctx, u.Cells, input.Cell, (*cell.CommanderCell).MarkInProgress)
	return commander, err
}
