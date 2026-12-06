package cell

import "fmt"

type Workspace struct {
	driver  string
	windows []WorkspaceWindow
}

func NewWorkspace(driver string, windows []WorkspaceWindow) (Workspace, error) {
	if driver == "" {
		return Workspace{}, fmt.Errorf("workspace driver is required")
	}
	return Workspace{driver: driver, windows: append([]WorkspaceWindow(nil), windows...)}, nil
}

func (w Workspace) Driver() string { return w.driver }

func (w Workspace) Windows() []WorkspaceWindow {
	return append([]WorkspaceWindow(nil), w.windows...)
}
