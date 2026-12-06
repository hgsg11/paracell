package cell

import "fmt"

type WorkspaceWindow struct {
	name    string
	command string
}

func NewWorkspaceWindow(name string, command string) (WorkspaceWindow, error) {
	if name == "" {
		return WorkspaceWindow{}, fmt.Errorf("workspace window name is required")
	}
	return WorkspaceWindow{name: name, command: command}, nil
}

func (w WorkspaceWindow) Name() string { return w.name }

func (w WorkspaceWindow) Command() string { return w.command }
