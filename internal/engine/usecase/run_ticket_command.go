package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/service"
)

type RunTicketCommandInput struct {
	Issue   string
	Command []string
}

type RunTicketCommandOutput struct {
	ExitCode int
	Started  bool
}

type RunTicketCommandUseCase struct {
	Cells    CellPort
	Commands CellCommandPort
}

func (u RunTicketCommandUseCase) Execute(ctx context.Context, input RunTicketCommandInput) (RunTicketCommandOutput, error) {
	if input.Issue == "" {
		return RunTicketCommandOutput{}, fmt.Errorf("issue is required")
	}
	if len(input.Command) == 0 || input.Command[0] == "" {
		return RunTicketCommandOutput{}, fmt.Errorf("command is required")
	}
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return RunTicketCommandOutput{}, err
	}
	group, err := service.FindStartedTicketGroupService(set.Tickets, set.Groups, input.Issue)
	if err != nil {
		return RunTicketCommandOutput{}, err
	}
	commander, _, err := set.cellByGroupID(group.ID())
	if err != nil {
		return RunTicketCommandOutput{}, fmt.Errorf("issue %s: %w", input.Issue, err)
	}
	targets, _ := cell.SelectCellGroupMembersService(group.ID(), set.Targets, nil)
	exitCode, started, err := u.Commands.RunInCell(ctx, cell.BuildWorkspaceResourceService(group, commander, targets), input.Command)
	output := RunTicketCommandOutput{ExitCode: exitCode, Started: started}
	if err != nil {
		return output, fmt.Errorf("run command in cell %s: %w", group.Name(), err)
	}
	return output, nil
}
