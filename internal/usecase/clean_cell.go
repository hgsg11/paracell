package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
)

type CleanCellInput struct {
	Cell string
	// BySync makes Cell the exact CellGroup ID and cleans the Cell only when
	// paracell sync cleans it, so an unattended sync never removes another
	// Cell, such as an abandoned one, that a person has to check first.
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
	if err := commander.EnsureCanBeCleaned(); err != nil {
		return err
	}
	if input.BySync && !commander.IsCleanedBySync() {
		return fmt.Errorf("cell %q is not cleaned by sync (progress: %s)", input.Cell, commander.Progress)
	}
	drivers := group.ResourceDrivers(commander.Workspace.Driver)
	workspace, err := u.WorkspaceFactory.Workspace(drivers.Workspace)
	if err != nil {
		return err
	}
	containers, err := u.ContainerFactory.Container(drivers.Container)
	if err != nil {
		return err
	}
	source, err := u.SourceFactory.Source(drivers.Source)
	if err != nil {
		return err
	}
	targets, dependencies := cell.SelectCellGroupMembersService(group.ID, cells.Targets, cells.Dependencies)
	if err := ignoreNotFound(workspace.CleanWorkspace(ctx, group.WorkspaceResource(commander.Workspace))); err != nil {
		return err
	}
	containerResources := cell.BuildContainerResourcesService(group, targets, dependencies, nil)
	if err := ignoreNotFound(containers.CleanContainers(ctx, containerResources)); err != nil {
		return err
	}
	// Nested worktrees go first. The Cell directory, with the copied workspace
	// files, is removed only after every worktree is gone, so a worktree that
	// failed to be removed keeps its work.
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
			if current.ID != group.ID {
				groups = append(groups, current)
			}
		}
		commanders := make([]cell.CommanderCell, 0, len(latest.Commanders))
		for _, current := range latest.Commanders {
			if current.CellGroupID != group.ID {
				commanders = append(commanders, current)
			}
		}
		remainingTargets := make([]cell.TargetCell, 0, len(latest.Targets))
		for _, target := range latest.Targets {
			if target.CellGroupID != group.ID {
				remainingTargets = append(remainingTargets, target)
			}
		}
		remainingDependencies := make([]cell.DependencyCell, 0, len(latest.Dependencies))
		for _, dependency := range latest.Dependencies {
			if dependency.CellGroupID != group.ID {
				remainingDependencies = append(remainingDependencies, dependency)
			}
		}
		next := NewCellSet(groups, commanders, remainingTargets, remainingDependencies)
		next.Queue = latest.Queue
		// Keep the Reviews of the other Cells: a Review missing from next is deleted.
		next.Reviews = latest.Reviews
		next.removeReview(group.ID)
		return next, nil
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
