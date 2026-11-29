package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/cell"
)

type MarkCellAbandonedInput struct {
	Cell string
}

type MarkCellAbandonedUseCase struct {
	Cells CellPort
}

// Execute marks the resolved Cell abandoned. It fails when the Cell is already merged or abandoned.
// The QueueEntry the Cell started from is removed in the same state update; the
// queued Cells it released are started by paracell sync.
func (u MarkCellAbandonedUseCase) Execute(ctx context.Context, input MarkCellAbandonedInput) (cell.CommanderCell, error) {
	return finishCommander(ctx, u.Cells, input.Cell, (*cell.CommanderCell).MarkAbandoned)
}
