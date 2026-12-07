package cell

type WorkspaceResource struct {
	name             string
	cellName         string
	project          string
	displayLabel     string
	workingDirectory string
	windows          []WorkspaceWindow
}

func NewWorkspaceResource(name string, cellName string, project string, displayLabel string, workingDirectory string, windows []WorkspaceWindow) WorkspaceResource {
	return WorkspaceResource{name: name, cellName: cellName, project: project, displayLabel: displayLabel, workingDirectory: workingDirectory, windows: append([]WorkspaceWindow(nil), windows...)}
}

func (r WorkspaceResource) Name() string { return r.name }

func (r WorkspaceResource) CellName() string { return r.cellName }

func (r WorkspaceResource) Project() string { return r.project }

func (r WorkspaceResource) DisplayLabel() string { return r.displayLabel }

func (r WorkspaceResource) WorkingDirectory() string { return r.workingDirectory }

func (r WorkspaceResource) Windows() []WorkspaceWindow {
	return append([]WorkspaceWindow(nil), r.windows...)
}

func (r WorkspaceResource) SocketName() string {
	return WorkspaceSocketName(r.project)
}

func WorkspaceSocketName(project string) string {
	return "paracell-" + SafeResourceName(project, "project")
}

func RootWorkspaceName(project string) string {
	return project + "-root"
}
