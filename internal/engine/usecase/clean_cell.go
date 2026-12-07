package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/service"
)

type CleanCellInput struct {
	Cell string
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
	commander, group, err := cells.resolve(input.Cell)
	if err != nil {
		return err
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
		latest.removeCellGroup(group.ID())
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
