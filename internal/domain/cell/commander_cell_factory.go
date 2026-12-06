package cell

type CommanderCellFactory struct{}

func (CommanderCellFactory) Restore(id, cellGroupID string, workspace Workspace, status string, version uint64) (CommanderCell, error) {
	validatedStatus, err := NewCellStatus(status)
	if err != nil {
		return CommanderCell{}, err
	}
	if err := requireRestoredVersion("CommanderCell", id, version); err != nil {
		return CommanderCell{}, err
	}
	commander, err := NewCommanderCell(id, cellGroupID, workspace)
	if err != nil {
		return CommanderCell{}, err
	}
	commander.status, commander.version = validatedStatus, version
	return commander, nil
}
