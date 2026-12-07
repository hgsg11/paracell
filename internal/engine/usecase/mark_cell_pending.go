package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type MarkCellPendingInput struct {
	Cell string
}

type MarkCellPendingUseCase struct {
	Cells CellPort
}

func (u MarkCellPendingUseCase) Execute(ctx context.Context, input MarkCellPendingInput) (cell.CommanderCell, error) {
	commander, _, _, err := updateCommander(ctx, u.Cells, input.Cell, func(commander *cell.CommanderCell) error {
		commander.MarkPending()
		return nil
	})
	return commander, err
}
