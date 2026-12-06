package cell

import (
	"fmt"
	"path/filepath"
)

type CellGroup struct {
	id                 string
	ticketID           string
	issue              string
	project            string
	templateName       string
	sourceDriver       string
	containerDriver    string
	notificationDriver string
	creation           CellCreation
	version            uint64
}

func NewCellGroup(id, issue, project, templateName, sourceDriver, containerDriver, notificationDriver, ticketID string) (CellGroup, error) {
	if id == "" || issue == "" || templateName == "" {
		return CellGroup{}, fmt.Errorf("cell group id, issue, and template are required")
	}
	if sourceDriver == "" || containerDriver == "" || notificationDriver == "" {
		return CellGroup{}, fmt.Errorf("cell group %q requires source, container, and notification drivers", id)
	}
	return CellGroup{
		id: id, ticketID: ticketID, issue: issue, project: project, templateName: templateName,
		sourceDriver: sourceDriver, containerDriver: containerDriver, notificationDriver: notificationDriver,
		creation: NewCellCreation(),
	}, nil
}

func (c CellGroup) ID() string { return c.id }

func (c CellGroup) TicketID() string { return c.ticketID }

func (c CellGroup) Issue() string { return c.issue }

func (c CellGroup) Project() string { return c.project }

func (c CellGroup) Template() string { return c.templateName }

func (c CellGroup) SourceDriver() string { return c.sourceDriver }

func (c CellGroup) ContainerDriver() string { return c.containerDriver }

func (c CellGroup) NotificationDriver() string { return c.notificationDriver }

func (c CellGroup) Creation() CellCreation { return c.creation }

func (c CellGroup) Version() uint64 { return c.version }

func (c *CellGroup) BeginCreation() {
	c.creation = CellCreation{status: CreationCreating}
}

func (c *CellGroup) FailCreation(stage CreationStage, err error) {
	message := ""
	if err != nil {
		message = err.Error()
	}
	c.creation = CellCreation{status: CreationFailed, failedStage: stage, lastError: message}
}

func (c *CellGroup) FinishCreation() {
	c.creation = NewCellCreation()
}

func (c CellGroup) Name() string {
	return NewCellName(c.issue)
}

func (c CellGroup) Matches(identifier string) bool {
	return c.id == identifier || c.issue == identifier || c.Name() == identifier
}

func FindTicketGroup(groups []CellGroup, ticketID string) (CellGroup, bool) {
	if ticketID == "" {
		return CellGroup{}, false
	}
	for _, group := range groups {
		if group.ticketID == ticketID {
			return group, true
		}
	}
	return CellGroup{}, false
}

func (c CellGroup) ResourcePrefix() string {
	return fmt.Sprintf("paracell-%s-%s", SafeResourceName(c.project, "project"), c.Name())
}

func (c CellGroup) WorkspaceName() string {
	return SafeResourceName(c.project, "project") + "-" + c.Name()
}

func (c CellGroup) CellDirectory() string {
	return filepath.Join(".paracell", "cells", c.Name())
}
