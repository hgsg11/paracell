package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/cell"
)

type MarkCellMergedInput struct {
	Cell string
}

type MarkCellMergedUseCase struct {
	Cells CellPort
}

// Execute marks the resolved Cell merged. It fails when the Cell is already merged or abandoned.
// The QueueEntry the Cell started from is removed in the same state update; the
// queued Cells it released are started by paracell sync.
func (u MarkCellMergedUseCase) Execute(ctx context.Context, input MarkCellMergedInput) (cell.CommanderCell, error) {
	return finishCommander(ctx, u.Cells, input.Cell, (*cell.CommanderCell).MarkMerged)
}
