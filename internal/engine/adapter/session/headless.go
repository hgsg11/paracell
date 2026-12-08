package session

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type HeadlessAdapter struct{}

func NewHeadlessAdapter() HeadlessAdapter { return HeadlessAdapter{} }

func (HeadlessAdapter) CreateWorkspace(context.Context, cell.WorkspaceResource) error {
	return nil
}

func (HeadlessAdapter) CleanWorkspace(context.Context, cell.WorkspaceResource) error {
	return nil
}

func (HeadlessAdapter) EnterCommand(_ context.Context, resource cell.WorkspaceResource) (*exec.Cmd, error) {
	return nil, headlessCellError(resource)
}

func (HeadlessAdapter) EnterWorkspace(_ context.Context, resource cell.WorkspaceResource) error {
	return headlessCellError(resource)
}

func (HeadlessAdapter) EnterRootWorkspace(_ context.Context, project string) error {
	return fmt.Errorf("project %s has no root workspace because the workspace driver is headless", project)
}

func (HeadlessAdapter) ExitWorkspace(context.Context) error {
	return fmt.Errorf("there is no workspace to exit because the workspace driver is headless")
}

func headlessCellError(resource cell.WorkspaceResource) error {
	return fmt.Errorf("cell %s has no workspace because its workspace driver is headless", resource.CellName())
}
