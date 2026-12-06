package usecase

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type EnterCellInput struct {
	Cell string
}

type EnterCellUseCase struct {
	Cells            CellPort
	WorkspaceFactory WorkspaceProviderFactory
}

func (u EnterCellUseCase) Execute(ctx context.Context, input EnterCellInput) (*exec.Cmd, error) {
	cells, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return nil, err
	}
	commander, group, err := cells.resolve(input.Cell)
	if err != nil {
		return nil, err
	}
	workspace, err := u.WorkspaceFactory.Workspace(commander.Workspace().Driver())
	if err != nil {
		return nil, fmt.Errorf("cell %s: %w", group.Name(), err)
	}
	targets, _ := cell.SelectCellGroupMembersService(group.ID(), cells.Targets, nil)
	return workspace.EnterCommand(ctx, cell.BuildWorkspaceResourceService(group, commander, targets))
}
