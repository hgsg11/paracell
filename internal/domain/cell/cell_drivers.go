package cell

import "github.com/hgsg11/paracell/internal/domain/template"

type CellDrivers struct {
	Source       template.SourceDriverType
	Container    template.ContainerDriverType
	Workspace    template.WorkspaceDriverType
	Notification template.NotificationDriverType
}

func NewCellDrivers(source template.SourceDriverType, container template.ContainerDriverType, workspace template.WorkspaceDriverType, notification template.NotificationDriverType) CellDrivers {
	return CellDrivers{Source: source, Container: container, Workspace: workspace, Notification: notification}
}
