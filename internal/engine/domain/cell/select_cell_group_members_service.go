package cell

func SelectCellGroupMembersService(groupID string, targets []TargetCell, dependencies []DependencyCell) ([]TargetCell, []DependencyCell) {
	var selectedTargets []TargetCell
	for _, target := range targets {
		if target.cellGroupID == groupID {
			selectedTargets = append(selectedTargets, target)
		}
	}
	var selectedDependencies []DependencyCell
	for _, dependency := range dependencies {
		if dependency.cellGroupID == groupID {
			selectedDependencies = append(selectedDependencies, dependency)
		}
	}
	return selectedTargets, selectedDependencies
}
