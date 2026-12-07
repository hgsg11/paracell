package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

func updateCommander(ctx context.Context, cells CellPort, identifier string, change func(*cell.CommanderCell) error) (cell.CommanderCell, cell.CellGroup, []cell.TargetCell, error) {
	var updated cell.CommanderCell
	var updatedGroup cell.CellGroup
	var targets []cell.TargetCell
	if err := cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		commander, group, err := set.resolve(identifier)
		if err != nil {
			return CellSet{}, err
		}
		if err := change(&commander); err != nil {
			return CellSet{}, err
		}
		if err := set.replaceCommander(commander); err != nil {
			return CellSet{}, err
		}
		updated, updatedGroup = commander, group
		targets, _ = cell.SelectCellGroupMembersService(group.ID(), set.Targets, nil)
		return set, nil
	}); err != nil {
		return cell.CommanderCell{}, cell.CellGroup{}, nil, err
	}
	return updated, updatedGroup, targets, nil
}
