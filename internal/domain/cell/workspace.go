package cell

import "github.com/hgsg11/paracell/internal/domain/template"

type Workspace struct {
	Driver  template.WorkspaceDriverType
	Windows []WorkspaceWindow
}

func NewWorkspace(driver template.WorkspaceDriverType, windows []WorkspaceWindow) Workspace {
	return Workspace{Driver: driver, Windows: append([]WorkspaceWindow(nil), windows...)}
}
