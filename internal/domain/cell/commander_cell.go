package cell

import "fmt"

type CommanderCell struct {
	id          string
	cellGroupID string
	workspace   Workspace
	status      CellStatus
	version     uint64
}

func NewCommanderCell(id string, cellGroupID string, workspace Workspace) (CommanderCell, error) {
	if id == "" || cellGroupID == "" {
		return CommanderCell{}, fmt.Errorf("commander cell id and CellGroup reference are required")
	}
	return CommanderCell{id: id, cellGroupID: cellGroupID, workspace: workspace, status: Ready}, nil
}

func (c CommanderCell) ID() string { return c.id }

func (c CommanderCell) CellGroupID() string { return c.cellGroupID }

func (c CommanderCell) Workspace() Workspace { return c.workspace }

func (c CommanderCell) Status() CellStatus { return c.status }

func (c CommanderCell) Version() uint64 { return c.version }

func (c *CommanderCell) MarkPending() {
	c.status = Pending
}

func (c *CommanderCell) MarkReady() {
	c.status = Ready
}
