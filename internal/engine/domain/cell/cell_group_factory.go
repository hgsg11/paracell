package cell

import "fmt"

type CellGroupFactory struct{}

func (CellGroupFactory) Restore(id, ticketID, issue, project, templateName, sourceDriver, containerDriver, notificationDriver, creationStatus, failedStage, lastError string, version uint64) (CellGroup, error) {
	group, err := NewCellGroup(id, issue, project, templateName, sourceDriver, containerDriver, notificationDriver, ticketID)
	if err != nil {
		return CellGroup{}, err
	}
	status, err := NewCreationStatus(creationStatus)
	if err != nil {
		return CellGroup{}, err
	}
	if status == CreationFailed || failedStage != "" {
		if _, err := NewCreationStage(failedStage); err != nil {
			return CellGroup{}, fmt.Errorf("restore CellGroup %q creation: %w", id, err)
		}
	}
	if err := requireRestoredVersion("CellGroup", id, version); err != nil {
		return CellGroup{}, err
	}
	group.creation = CellCreation{status: status, failedStage: CreationStage(failedStage), lastError: lastError}
	group.version = version
	return group, nil
}
