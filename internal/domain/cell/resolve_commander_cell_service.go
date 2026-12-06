package cell

func ResolveCommanderCellService(groups []CellGroup, commanders []CommanderCell, identifier string) (CommanderCell, bool) {
	for _, group := range groups {
		if !group.Matches(identifier) {
			continue
		}
		for _, commander := range commanders {
			if commander.cellGroupID == group.id {
				return commander, true
			}
		}
		return CommanderCell{}, false
	}
	return CommanderCell{}, false
}
