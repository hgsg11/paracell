package cell

import "fmt"

type CommanderCell struct {
	ID          string
	CellGroupID string
	Workspace   Workspace
	Status      CellStatus
	Version     CellVersion
}

func NewCommanderCell(id string, cellGroupID string, workspace Workspace) (CommanderCell, error) {
	if id == "" || cellGroupID == "" {
		return CommanderCell{}, fmt.Errorf("commander cell id and CellGroup reference are required")
	}
	return CommanderCell{
		ID: id, CellGroupID: cellGroupID,
		Workspace: NewWorkspace(workspace.Driver, workspace.Windows),
		Status:    Ready,
	}, nil
}

func (c *CommanderCell) MarkPending() {
	c.Status = Pending
}

func (c *CommanderCell) MarkReady() {
	c.Status = Ready
}
