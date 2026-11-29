package state

import (
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/template"
)

// cellRecord is the JSON stored in the record column of one cells row: one
// CellGroup and the Cells that belong to it. The adapter owns this shape so that
// domain types are never serialized directly. The row version lives only in the
// version column.
type cellRecord struct {
	CellGroup    *cellGroupRecord   `json:"cellGroup"`
	Commander    commanderRecord    `json:"commander"`
	Targets      []targetRecord     `json:"targets"`
	Dependencies []dependencyRecord `json:"dependencies"`
}

type cellGroupRecord struct {
	ID                 string         `json:"id"`
	QueueEntryID       string         `json:"queueEntryId,omitempty"`
	Note               string         `json:"note"`
	Issue              string         `json:"issue"`
	Project            string         `json:"project"`
	Template           string         `json:"template"`
	NotificationDriver string         `json:"notificationDriver"`
	SourceDriver       string         `json:"sourceDriver"`
	ContainerDriver    string         `json:"containerDriver"`
	Creation           creationRecord `json:"creation"`
}

type creationRecord struct {
	Status      string `json:"status"`
	FailedStage string `json:"failedStage"`
	LastError   string `json:"lastError"`
}

type commanderRecord struct {
	ID          string          `json:"id"`
	CellGroupID string          `json:"cellGroupId"`
	Workspace   workspaceRecord `json:"workspace"`
	Status      string          `json:"status"`
	Progress    string          `json:"progress"`
}

type workspaceRecord struct {
	Driver  string         `json:"driver"`
	Windows []windowRecord `json:"windows"`
}

type windowRecord struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

type targetRecord struct {
	ID          string            `json:"id"`
	CellGroupID string            `json:"cellGroupId"`
	Name        string            `json:"name"`
	Source      *sourceRecord     `json:"source"`
	Containers  []containerRecord `json:"containers"`
}

type sourceRecord struct {
	Path   string `json:"path"`
	Base   string `json:"base"`
	Branch string `json:"branch"`
}

type containerRecord struct {
	Network         []string `json:"network"`
	SourceContainer string   `json:"sourceContainer"`
	Mode            string   `json:"mode"`
}

type dependencyRecord struct {
	ID          string          `json:"id"`
	CellGroupID string          `json:"cellGroupId"`
	Name        string          `json:"name"`
	Container   containerRecord `json:"container"`
}

func newCellRecord(group cell.CellGroup, commander cell.CommanderCell, targets []cell.TargetCell, dependencies []cell.DependencyCell) cellRecord {
	record := cellRecord{
		CellGroup: &cellGroupRecord{
			ID: group.ID, QueueEntryID: group.QueueEntryID, Note: group.Note, Issue: group.Issue, Project: group.Project, Template: group.Template,
			NotificationDriver: string(group.NotificationDriver), SourceDriver: string(group.SourceDriver), ContainerDriver: string(group.ContainerDriver),
			Creation: creationRecord{Status: string(group.Creation.Status), FailedStage: string(group.Creation.FailedStage), LastError: group.Creation.LastError},
		},
		Commander: commanderRecord{
			ID: commander.ID, CellGroupID: commander.CellGroupID,
			Workspace: workspaceRecord{Driver: string(commander.Workspace.Driver)},
			Status:    string(commander.Status), Progress: string(commander.Progress),
		},
	}
	for _, window := range commander.Workspace.Windows {
		record.Commander.Workspace.Windows = append(record.Commander.Workspace.Windows, windowRecord{Name: window.Name, Command: window.Command})
	}
	for _, target := range targets {
		item := targetRecord{ID: target.ID, CellGroupID: target.CellGroupID, Name: target.Name}
		if target.Source != nil {
			item.Source = &sourceRecord{Path: target.Source.Path, Base: target.Source.Base, Branch: target.Source.Branch}
		}
		for _, container := range target.Containers {
			item.Containers = append(item.Containers, newContainerRecord(*container))
		}
		record.Targets = append(record.Targets, item)
	}
	for _, dependency := range dependencies {
		record.Dependencies = append(record.Dependencies, dependencyRecord{
			ID: dependency.ID, CellGroupID: dependency.CellGroupID, Name: dependency.Name, Container: newContainerRecord(dependency.Container),
		})
	}
	return record
}

func newContainerRecord(container cell.Container) containerRecord {
	record := containerRecord{SourceContainer: container.SourceContainer, Mode: string(container.Mode)}
	if len(container.Network) > 0 {
		record.Network = append([]string(nil), container.Network...)
	}
	return record
}

// restore rebuilds the domain models of one row. The factories validate the raw
// values; Target and Dependency Cells keep their existing restore functions.
func (r cellRecord) restore(version uint64) (cell.CellGroup, cell.CommanderCell, []cell.TargetCell, []cell.DependencyCell, error) {
	raw := r.CellGroup
	group, err := cell.CellGroupFactory{}.Restore(raw.ID, raw.QueueEntryID, raw.Issue, raw.Project, raw.Template, raw.Note, raw.SourceDriver, raw.ContainerDriver, raw.NotificationDriver, raw.Creation.Status, raw.Creation.FailedStage, raw.Creation.LastError)
	if err != nil {
		return cell.CellGroup{}, cell.CommanderCell{}, nil, nil, err
	}
	windows := make([]cell.RestoredWorkspaceWindow, 0, len(r.Commander.Workspace.Windows))
	for _, window := range r.Commander.Workspace.Windows {
		windows = append(windows, cell.RestoredWorkspaceWindow{Name: window.Name, Command: window.Command})
	}
	commander, err := cell.CommanderCellFactory{}.Restore(r.Commander.ID, r.Commander.CellGroupID, r.Commander.Workspace.Driver, windows, r.Commander.Status, r.Commander.Progress, version)
	if err != nil {
		return cell.CellGroup{}, cell.CommanderCell{}, nil, nil, err
	}
	targets := make([]cell.TargetCell, 0, len(r.Targets))
	for _, stored := range r.Targets {
		target, err := cell.RestoreTargetCell(stored.toDomain())
		if err != nil {
			return cell.CellGroup{}, cell.CommanderCell{}, nil, nil, err
		}
		targets = append(targets, target)
	}
	dependencies := make([]cell.DependencyCell, 0, len(r.Dependencies))
	for _, stored := range r.Dependencies {
		dependency, err := cell.RestoreDependencyCell(cell.DependencyCell{ID: stored.ID, CellGroupID: stored.CellGroupID, Name: stored.Name, Container: stored.Container.toDomain()})
		if err != nil {
			return cell.CellGroup{}, cell.CommanderCell{}, nil, nil, err
		}
		dependencies = append(dependencies, dependency)
	}
	return group, commander, targets, dependencies, nil
}

func (r targetRecord) toDomain() cell.TargetCell {
	target := cell.TargetCell{ID: r.ID, CellGroupID: r.CellGroupID, Name: r.Name}
	if r.Source != nil {
		target.Source = &cell.Source{Path: r.Source.Path, Base: r.Source.Base, Branch: r.Source.Branch}
	}
	for _, container := range r.Containers {
		value := container.toDomain()
		target.Containers = append(target.Containers, &value)
	}
	return target
}

func (r containerRecord) toDomain() cell.Container {
	return cell.Container{Network: append([]string(nil), r.Network...), SourceContainer: r.SourceContainer, Mode: template.Mode(r.Mode)}
}
