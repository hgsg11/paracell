package service

import (
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
)

type RuntimeCellIDGenerator interface {
	NewID() string
}

func InstantiateCellsService(group cell.CellGroup, commanderSpec template.CommanderCellSpec, targetSpecs []template.TargetCellSpec, dependencySpecs []template.DependencyCellSpec, workspaceDriver template.WorkspaceDriverType, branchPrefix string, commanderID string, ids RuntimeCellIDGenerator) (cell.CommanderCell, []cell.TargetCell, []cell.DependencyCell, error) {
	dependencies := make([]cell.DependencyCell, 0, len(dependencySpecs))
	for _, dependencySpec := range dependencySpecs {
		id := ids.NewID()
		container, err := cell.NewContainer(nil, dependencySpec.Name)
		if err != nil {
			return cell.CommanderCell{}, nil, nil, err
		}
		dependency, err := cell.NewDependencyCell(id, group.ID(), dependencySpec.Name, container)
		if err != nil {
			return cell.CommanderCell{}, nil, nil, err
		}
		dependencies = append(dependencies, dependency)
	}
	targets := make([]cell.TargetCell, 0, len(targetSpecs))
	for _, targetSpec := range targetSpecs {
		id := ids.NewID()
		var source *cell.Source
		if targetSpec.Source != nil {
			value, err := cell.NewSource(targetSpec.Source.Path, targetSpec.Source.Base, branchPrefix+group.Issue())
			if err != nil {
				return cell.CommanderCell{}, nil, nil, err
			}
			source = &value
		}
		containers := make([]cell.Container, 0, len(targetSpec.Containers))
		for _, containerSpec := range targetSpec.Containers {
			value, err := cell.NewContainer(nil, containerSpec.Name)
			if err != nil {
				return cell.CommanderCell{}, nil, nil, err
			}
			containers = append(containers, value)
		}
		target, err := cell.NewTargetCell(id, group.ID(), targetSpec.Name, source, containers)
		if err != nil {
			return cell.CommanderCell{}, nil, nil, err
		}
		targets = append(targets, target)
	}
	windows := make([]cell.WorkspaceWindow, 0, len(commanderSpec.Workspace.Windows))
	for _, item := range commanderSpec.Workspace.Windows {
		window, err := cell.NewWorkspaceWindow(item.Name, item.Command)
		if err != nil {
			return cell.CommanderCell{}, nil, nil, err
		}
		windows = append(windows, window)
	}
	workspace, err := cell.NewWorkspace(string(workspaceDriver), windows)
	if err != nil {
		return cell.CommanderCell{}, nil, nil, err
	}
	commander, err := cell.NewCommanderCell(commanderID, group.ID(), workspace)
	if err != nil {
		return cell.CommanderCell{}, nil, nil, err
	}
	return commander, targets, dependencies, nil
}
