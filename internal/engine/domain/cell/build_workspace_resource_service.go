package cell

func BuildWorkspaceResourceService(group CellGroup, commander CommanderCell, targets []TargetCell) WorkspaceResource {
	workingDirectory := "."
	for _, target := range targets {
		if target.source != nil {
			workingDirectory = group.CellDirectory()
			break
		}
	}
	name := group.Name()
	return NewWorkspaceResource(group.WorkspaceName(), name, group.project, name, workingDirectory, commander.workspace.windows)
}
