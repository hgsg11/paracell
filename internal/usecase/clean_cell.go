package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/service"
)

type CleanCellInput struct {
	Cell   string
	BySync bool
}

type CleanCellUseCase struct {
	Cells            CellPort
	SourceFactory    SourceProviderFactory
	CellDirectory    CellDirectoryPort
	ContainerFactory ContainerProviderFactory
	WorkspaceFactory WorkspaceProviderFactory
}

func (u CleanCellUseCase) Execute(ctx context.Context, input CleanCellInput) error {
	cells, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return err
	}
	find := cells.resolve
	if input.BySync {
		find = cells.cellByGroupID
	}
	commander, group, err := find(input.Cell)
	if err != nil {
		return err
	}
	if err := service.EnsureCellCleanableService(group, cells.Tickets); err != nil {
		return err
	}
	if input.BySync && !service.IsCleanedBySyncService(group, cells.Tickets) {
		return fmt.Errorf("cell %q is not cleaned by sync: its ticket is not merged", input.Cell)
	}
	workspace, err := u.WorkspaceFactory.Workspace(commander.Workspace().Driver())
	if err != nil {
		return fmt.Errorf("cell %s: %w", group.Name(), err)
	}
	containers, err := u.ContainerFactory.Container(group.ContainerDriver())
	if err != nil {
		return fmt.Errorf("cell %s: %w", group.Name(), err)
	}
	source, err := u.SourceFactory.Source(group.SourceDriver())
	if err != nil {
		return fmt.Errorf("cell %s: %w", group.Name(), err)
	}
	targets, dependencies := cell.SelectCellGroupMembersService(group.ID(), cells.Targets, cells.Dependencies)
	if err := ignoreNotFound(workspace.CleanWorkspace(ctx, cell.BuildWorkspaceResourceService(group, commander, targets))); err != nil {
		return err
	}
	containerResources := service.BuildContainerResourcesService(group, targets, dependencies, nil)
	if err := ignoreNotFound(containers.CleanContainers(ctx, containerResources)); err != nil {
		return err
	}
	sources := cell.BuildSourceResourcesService(group, targets)
	for i := len(sources) - 1; i >= 0; i-- {
		if err := ignoreNotFound(source.CleanSource(ctx, sources[i])); err != nil {
			return err
		}
	}
	if len(sources) > 0 {
		if err := u.CellDirectory.RemoveCellDirectory(ctx, cell.BuildCellResourceLayoutService(group, targets).CellDirectory()); err != nil {
			return err
		}
	}
	return u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		groups := make([]cell.CellGroup, 0, len(latest.Groups))
		for _, current := range latest.Groups {
			if current.ID() != group.ID() {
				groups = append(groups, current)
			}
		}
		commanders := make([]cell.CommanderCell, 0, len(latest.Commanders))
		for _, current := range latest.Commanders {
			if current.CellGroupID() != group.ID() {
				commanders = append(commanders, current)
			}
		}
		remainingTargets := make([]cell.TargetCell, 0, len(latest.Targets))
		for _, target := range latest.Targets {
			if target.CellGroupID() != group.ID() {
				remainingTargets = append(remainingTargets, target)
			}
		}
		remainingDependencies := make([]cell.DependencyCell, 0, len(latest.Dependencies))
		for _, dependency := range latest.Dependencies {
			if dependency.CellGroupID() != group.ID() {
				remainingDependencies = append(remainingDependencies, dependency)
			}
		}
		latest.Groups, latest.Commanders, latest.Targets, latest.Dependencies = groups, commanders, remainingTargets, remainingDependencies
		latest.removeReview(group.TicketID())
		return latest, nil
	})
}

func ignoreNotFound(err error) error {
	if err == nil {
		return nil
	}
	type multiUnwrapper interface {
		Unwrap() []error
	}
	if joined, ok := err.(multiUnwrapper); ok {
		var remaining error
		for _, nested := range joined.Unwrap() {
			remaining = errors.Join(remaining, ignoreNotFound(nested))
		}
		return remaining
	}
	type singleUnwrapper interface {
		Unwrap() error
	}
	if wrapped, ok := err.(singleUnwrapper); ok && errors.Is(wrapped.Unwrap(), domain.ErrNotFound) {
		return ignoreNotFound(wrapped.Unwrap())
	}
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	return err
}
