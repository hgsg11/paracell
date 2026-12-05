package cell

import (
	"fmt"
	"path/filepath"

	"github.com/hgsg11/paracell/internal/domain/template"
)

type CellGroup struct {
	ID                 string
	TicketID           string
	Issue              string
	Project            string
	Template           string
	NotificationDriver template.NotificationDriverType
	SourceDriver       template.SourceDriverType
	ContainerDriver    template.ContainerDriverType
	Creation           CellCreation
}

func NewCellGroup(id, issue, project, templateName string, source template.SourceDriverType, container template.ContainerDriverType, notification template.NotificationDriverType, ticketID string) (CellGroup, error) {
	if id == "" || issue == "" || templateName == "" {
		return CellGroup{}, fmt.Errorf("cell group id, issue, and template are required")
	}
	if _, err := template.NewSourceDriverType(string(source)); err != nil {
		return CellGroup{}, err
	}
	if container != template.None && container != template.Docker {
		return CellGroup{}, fmt.Errorf("invalid container driver type %q", container)
	}
	validatedNotification, err := template.NewNotificationDriverType(string(notification))
	if err != nil {
		return CellGroup{}, err
	}
	return CellGroup{
		ID: id, TicketID: ticketID, Issue: issue, Project: project, Template: templateName,
		SourceDriver: source, ContainerDriver: container, NotificationDriver: validatedNotification,
		Creation: NewCellCreation(),
	}, nil
}

func (c *CellGroup) BeginCreation() {
	creation := NewCellCreation()
	creation.Status = CreationCreating
	c.Creation = creation
}

func (c *CellGroup) FailCreation(stage CreationStage, err error) {
	c.Creation.Status = CreationFailed
	c.Creation.FailedStage = stage
	c.Creation.LastError = ""
	if err != nil {
		c.Creation.LastError = err.Error()
	}
}

func (c *CellGroup) FinishCreation() {
	c.Creation.Status = CreationReady
	c.Creation.FailedStage = ""
	c.Creation.LastError = ""
}

func (c CellGroup) Name() CellName {
	return NewCellName(c.Issue)
}

// Matches reports whether identifier names this CellGroup by its ID, issue, or Cell name.
func (c CellGroup) Matches(identifier string) bool {
	return c.ID == identifier || c.Issue == identifier || c.Name().Value == identifier
}

func (c CellGroup) ResourcePrefix() string {
	return fmt.Sprintf("paracell-%s-%s", SafeResourceName(c.Project, "project"), c.Name().Value)
}

func (c CellGroup) ResourceDrivers(workspaceDriver template.WorkspaceDriverType) CellDrivers {
	return NewCellDrivers(c.SourceDriver, c.ContainerDriver, workspaceDriver, c.NotificationDriver)
}

func (c CellGroup) WorkspaceName() string {
	return SafeResourceName(c.Project, "project") + "-" + c.Name().Value
}

func (c CellGroup) WorkspaceResource(workspace Workspace) WorkspaceResource {
	workingDirectory := filepath.Join(".paracell", "cells", c.Name().Value)
	return NewWorkspaceResource(c.WorkspaceName(), c.Name().Value, c.Project, c.Name().Value, workingDirectory, workspace.Windows)
}
