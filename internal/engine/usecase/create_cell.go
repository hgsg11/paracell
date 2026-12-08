package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/service"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
)

type ForkCellInput struct {
	Issue    string
	Template string
	Prefix   string
	Command  string
	TicketID string
	Headless bool
}

type ForkCellUseCase struct {
	Config           ConfigPort
	Cells            CellPort
	SourceFactory    SourceProviderFactory
	CellDirectory    CellDirectoryPort
	ContainerFactory ContainerProviderFactory
	WorkspaceFactory WorkspaceProviderFactory
	IDs              IDGenerator
}

func (u ForkCellUseCase) Execute(ctx context.Context, input ForkCellInput) (cell.CommanderCell, error) {
	cfg, err := u.Config.Load(ctx)
	if err != nil {
		return cell.CommanderCell{}, err
	}
	prefixName := input.Prefix
	if prefixName == "" {
		prefixName = template.FeatPrefix
	}
	branchPrefix, err := cfg.BranchPrefix(prefixName)
	if err != nil {
		return cell.CommanderCell{}, err
	}
	commanderID := u.IDs.NewID()
	name := cell.NewCellName(input.Issue)
	resolved, err := cfg.Resolve(input.Template, template.NewTemplateVars(input.Issue, name, cfg.ProjectName, input.Command))
	if err != nil {
		return cell.CommanderCell{}, err
	}
	if resolved.Commander == nil {
		return cell.CommanderCell{}, fmt.Errorf("template %q does not define a CommanderCell", input.Template)
	}
	current, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return cell.CommanderCell{}, err
	}
	if err := cell.EnsureCommanderCellUniqueService(current.Groups, input.Issue, name); err != nil {
		return cell.CommanderCell{}, err
	}
	group, err := cell.NewCellGroup(u.IDs.NewID(), input.Issue, cfg.ProjectName, resolved.Name, string(cfg.SourceDriverType), string(cfg.ContainerDriverType), string(cfg.NotificationDriverType), input.TicketID)
	if err != nil {
		return cell.CommanderCell{}, err
	}
	workspaceDriver := cfg.WorkspaceDriverType
	if input.Headless {
		workspaceDriver = template.Headless
	}
	commander, targets, dependencies, err := service.InstantiateCellsService(group, *resolved.Commander, resolved.Targets, resolved.Dependencies, workspaceDriver, branchPrefix, commanderID, u.IDs)
	if err != nil {
		return cell.CommanderCell{}, err
	}
	source, err := u.SourceFactory.Source(group.SourceDriver())
	if err != nil {
		return cell.CommanderCell{}, fmt.Errorf("cell %s: %w", name, err)
	}
	containers, err := u.ContainerFactory.Container(group.ContainerDriver())
	if err != nil {
		return cell.CommanderCell{}, fmt.Errorf("cell %s: %w", name, err)
	}
	workspace, err := u.WorkspaceFactory.Workspace(commander.Workspace().Driver())
	if err != nil {
		return cell.CommanderCell{}, fmt.Errorf("cell %s: %w", name, err)
	}
	group.BeginCreation()
	if err := u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		if err := cell.EnsureCommanderCellUniqueService(latest.Groups, input.Issue, name); err != nil {
			return CellSet{}, err
		}
		if input.TicketID != "" {
			if err := startTicket(&latest, input.TicketID); err != nil {
				return CellSet{}, err
			}
		}
		latest.Groups = append(latest.Groups, group)
		latest.Commanders = append(latest.Commanders, commander)
		latest.Targets = append(latest.Targets, targets...)
		latest.Dependencies = append(latest.Dependencies, dependencies...)
		return latest, nil
	}); err != nil {
		return cell.CommanderCell{}, err
	}
	runner := cellCreationRunner{
		Cells: u.Cells, Source: source, CellDirectory: u.CellDirectory, Containers: containers, Workspace: workspace,
		WorkspaceCopy: cfg.WorkspaceCopy, Group: &group, Commander: &commander, Targets: targets, Dependencies: dependencies,
		TargetSpecs: resolved.Targets,
	}
	var cellSet CellSet
	if err := runner.reload(ctx, &cellSet); err != nil {
		return cell.CommanderCell{}, err
	}
	if err := runner.run(ctx, &cellSet); err != nil {
		return cell.CommanderCell{}, err
	}
	return commander, nil
}

type cellCreationRunner struct {
	Cells          CellPort
	Source         SourcePort
	CellDirectory  CellDirectoryPort
	Containers     ContainerPort
	Workspace      WorkspacePort
	Group          *cell.CellGroup
	Commander      *cell.CommanderCell
	Targets        []cell.TargetCell
	Dependencies   []cell.DependencyCell
	TargetSpecs    []template.TargetCellSpec
	WorkspaceCopy  []string
	BeforeTerminal func() error
}

func (r cellCreationRunner) run(ctx context.Context, cells *CellSet) error {
	stages := []cell.CreationStage{cell.CreationStageSource, cell.CreationStageContainers, cell.CreationStageWorkspace}
	for _, stage := range stages {
		if err := r.runStage(ctx, stage); err != nil {
			rollbackErr := r.rollbackContainers(context.WithoutCancel(ctx), stage)
			return r.fail(ctx, cells, stage, errors.Join(err, rollbackErr))
		}
		if stage == cell.CreationStageWorkspace {
			if r.BeforeTerminal != nil {
				if err := r.BeforeTerminal(); err != nil {
					return r.fail(ctx, cells, stage, err)
				}
			}
			r.Group.FinishCreation()
		}
		saveCtx := ctx
		if stage == cell.CreationStageWorkspace && r.BeforeTerminal != nil {
			saveCtx = context.WithoutCancel(ctx)
		}
		if err := r.save(saveCtx, cells); err != nil {
			cleanupErr := r.cleanupUnpersistedStage(context.WithoutCancel(ctx), stage)
			rollbackErr := r.rollbackContainers(context.WithoutCancel(ctx), stage)
			return r.fail(ctx, cells, stage, errors.Join(fmt.Errorf("save %s stage: %w", stage, err), cleanupErr, rollbackErr))
		}
	}
	return nil
}

func (r cellCreationRunner) runStage(ctx context.Context, stage cell.CreationStage) error {
	switch stage {
	case cell.CreationStageSource:
		return r.createSources(ctx)
	case cell.CreationStageContainers:
		resources := service.BuildContainerResourcesService(*r.Group, r.Targets, r.Dependencies, r.TargetSpecs)
		networks, err := r.Containers.CreateContainers(ctx, resources)
		if err != nil {
			return err
		}
		for i := range r.Targets {
			r.Targets[i].RecordNetworks(resources.NetworksOfTarget(r.Targets[i].Name(), networks))
		}
		for i := range r.Dependencies {
			r.Dependencies[i].RecordNetworks(networks[r.Dependencies[i].Container().SourceContainer()])
		}
		return nil
	case cell.CreationStageWorkspace:
		return r.Workspace.CreateWorkspace(ctx, cell.BuildWorkspaceResourceService(*r.Group, *r.Commander, r.Targets))
	default:
		return fmt.Errorf("unsupported creation stage %q", stage)
	}
}

func (r cellCreationRunner) createSources(ctx context.Context) error {
	resources := cell.BuildSourceResourcesService(*r.Group, r.Targets)
	for _, resource := range resources {
		if err := r.Source.CreateSource(ctx, resource); err != nil {
			return err
		}
	}
	if len(resources) == 0 || len(r.WorkspaceCopy) == 0 {
		return nil
	}
	cellDirectory := cell.BuildCellResourceLayoutService(*r.Group, r.Targets).CellDirectory()
	return r.CellDirectory.CopyWorkspaceFiles(ctx, cellDirectory, r.WorkspaceCopy)
}

func (r cellCreationRunner) rollbackContainers(ctx context.Context, failedStage cell.CreationStage) error {
	resources := service.BuildContainerResourcesService(*r.Group, r.Targets, r.Dependencies, nil)
	if failedStage != cell.CreationStageWorkspace || !resources.HasContainers() {
		return nil
	}
	return ignoreNotFound(r.Containers.CleanContainers(ctx, resources))
}

func (r cellCreationRunner) cleanupUnpersistedStage(ctx context.Context, stage cell.CreationStage) error {
	if stage == cell.CreationStageWorkspace {
		return ignoreNotFound(r.Workspace.CleanWorkspace(ctx, cell.BuildWorkspaceResourceService(*r.Group, *r.Commander, r.Targets)))
	}
	if stage == cell.CreationStageContainers {
		return ignoreNotFound(r.Containers.CleanContainers(ctx, service.BuildContainerResourcesService(*r.Group, r.Targets, r.Dependencies, nil)))
	}
	return nil
}

func (r cellCreationRunner) fail(ctx context.Context, cells *CellSet, stage cell.CreationStage, createErr error) error {
	r.Group.FailCreation(stage, createErr)
	if err := r.save(context.WithoutCancel(ctx), cells); err != nil {
		return errors.Join(createErr, fmt.Errorf("save failed CellGroup: %w", err))
	}
	return createErr
}

func (r cellCreationRunner) save(ctx context.Context, cells *CellSet) error {
	if err := r.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		if err := latest.replaceGroup(*r.Group); err != nil {
			return CellSet{}, fmt.Errorf("CommanderCell %q not found", r.Group.Name())
		}
		if err := latest.replaceCommander(*r.Commander); err != nil {
			return CellSet{}, fmt.Errorf("CommanderCell %q not found", r.Group.Name())
		}
		for _, target := range r.Targets {
			if err := latest.replaceTarget(target); err != nil {
				return CellSet{}, err
			}
		}
		for _, dependency := range r.Dependencies {
			if err := latest.replaceDependency(dependency); err != nil {
				return CellSet{}, err
			}
		}
		return latest, nil
	}); err != nil {
		return err
	}
	return r.reload(ctx, cells)
}

func (r cellCreationRunner) reload(ctx context.Context, cells *CellSet) error {
	stored, err := r.Cells.LoadCells(ctx)
	if err != nil {
		return err
	}
	group, ok := stored.group(r.Group.ID())
	if !ok {
		return fmt.Errorf("CommanderCell %q not found", r.Group.Name())
	}
	commander, ok := stored.commander(r.Commander.ID())
	if !ok {
		return fmt.Errorf("CommanderCell %q not found", r.Group.Name())
	}
	for i := range r.Targets {
		target, ok := stored.target(r.Targets[i].ID())
		if !ok {
			return fmt.Errorf("TargetCell %q of cell %s not found", r.Targets[i].ID(), r.Group.Name())
		}
		r.Targets[i] = target
	}
	for i := range r.Dependencies {
		dependency, ok := stored.dependency(r.Dependencies[i].ID())
		if !ok {
			return fmt.Errorf("DependencyCell %q of cell %s not found", r.Dependencies[i].ID(), r.Group.Name())
		}
		r.Dependencies[i] = dependency
	}
	*r.Group, *r.Commander = group, commander
	*cells = stored
	return nil
}
