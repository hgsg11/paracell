package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type MarkCellReadyInput struct {
	Cell string
}

type MarkCellReadyUseCase struct {
	Cells               CellPort
	NotificationFactory NotificationProviderFactory
}

func (u MarkCellReadyUseCase) Execute(ctx context.Context, input MarkCellReadyInput) (cell.CommanderCell, error) {
	commander, group, targets, err := updateCommander(ctx, u.Cells, input.Cell, func(commander *cell.CommanderCell) error {
		commander.MarkReady()
		return nil
	})
	if err != nil {
		return cell.CommanderCell{}, err
	}
	if u.NotificationFactory == nil {
		return commander, nil
	}
	notifier, err := u.NotificationFactory.Notification(group.NotificationDriver())
	if err != nil {
		return cell.CommanderCell{}, fmt.Errorf("cell %s: %w", group.Name(), err)
	}
	if err := notifier.NotifyReady(ctx, cell.BuildWorkspaceResourceService(group, commander, targets), "Ready: "+group.Name()); err != nil {
		return cell.CommanderCell{}, err
	}
	return commander, nil
}
