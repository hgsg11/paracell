package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
)

type ForkCellInput struct {
	Issue    string
	Template string
	Prefix   string
	Command  string
	Note     *string
	// QueueEntryID is the QueueEntry the Cell starts from; empty for a direct fork.
	QueueEntryID string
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

func (u ForkCellUseCase) Execute(ctx context.Context, input ForkCellInput) (domain.CommanderCell, error) {
	cfg, err := u.Config.Load(ctx)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	prefixName := input.Prefix
	if prefixName == "" {
		prefixName = domain.FeatPrefix
	}
	branchPrefix, err := cfg.BranchPrefix(prefixName)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	commanderID := u.IDs.NewID()
	name := domain.NewCellName(input.Issue)
	resolved, err := cfg.Resolve(input.Template, domain.NewTemplateVars(input.Issue, name.Value, cfg.ProjectName, input.Command))
	if err != nil {
		return domain.CommanderCell{}, err
	}
	if resolved.Commander == nil {
		return domain.CommanderCell{}, fmt.Errorf("template %q does not define a CommanderCell", input.Template)
	}
	current, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	if err := domain.EnsureCommanderCellUniqueService(current.Groups, input.Issue, name); err != nil {
		return domain.CommanderCell{}, err
	}
	group, err := domain.NewCellGroup(u.IDs.NewID(), input.Issue, cfg.ProjectName, resolved.Name, cfg.SourceDriverType, cfg.ContainerDriverType, cfg.NotificationDriverType, input.QueueEntryID)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	if input.Note != nil {
		if err := group.SetNote(*input.Note); err != nil {
			return domain.CommanderCell{}, err
		}
	}
	commander, targets, dependencies, err := domain.InstantiateCellsService(group, *resolved.Commander, resolved.Targets, resolved.Dependencies, cfg.WorkspaceDriverType, branchPrefix, commanderID, u.IDs)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	source, err := u.SourceFactory.Source(cfg.SourceDriverType)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	containers, err := u.ContainerFactory.Container(cfg.ContainerDriverType)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	workspace, err := u.WorkspaceFactory.Workspace(cfg.WorkspaceDriverType)
	if err != nil {
		return domain.CommanderCell{}, err
	}
	group.BeginCreation()
	if err := u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		if err := domain.EnsureCommanderCellUniqueService(latest.Groups, input.Issue, name); err != nil {
			return CellSet{}, err
		}
		next := NewCellSet(append(latest.Groups, group), append(latest.Commanders, commander), append(latest.Targets, targets...), append(latest.Dependencies, dependencies...))
		next.Queue = latest.Queue
		// Keep the Reviews of the other Cells: a Review missing from next is deleted.
		next.Reviews = latest.Reviews
		return next, nil
	}); err != nil {
		return domain.CommanderCell{}, err
	}
	runner := cellCreationRunner{
		Cells: u.Cells, Source: source, CellDirectory: u.CellDirectory, Containers: containers, Workspace: workspace,
		WorkspaceCopy: cfg.WorkspaceCopy, Group: &group, Commander: &commander, Targets: targets, Dependencies: dependencies,
		ContainerTemplates: containerTemplates(resolved.Targets),
	}
	// The inserted CommanderCell received its first version from the state
	// adapter; continue from the persisted snapshot so later saves compare it.
	var cellSet CellSet
	if err := runner.reload(ctx, &cellSet); err != nil {
		return domain.CommanderCell{}, err
	}
	if err := runner.run(ctx, &cellSet); err != nil {
		return domain.CommanderCell{}, err
	}
	return commander, nil
}

func containerTemplates(targets []domain.TargetCellSpec) map[domain.ContainerTemplateKey]domain.ContainerTemplate {
	templates := make(map[domain.ContainerTemplateKey]domain.ContainerTemplate)
	for _, target := range targets {
		for _, container := range target.Containers {
			templates[domain.ContainerTemplateKey{Target: target.Name, Container: container.Name}] = container
		}
	}
	return templates
}

type cellCreationRunner struct {
	Cells              CellPort
	Source             SourcePort
	CellDirectory      CellDirectoryPort
	Containers         ContainerPort
	Workspace          WorkspacePort
	Group              *domain.CellGroup
	Commander          *domain.CommanderCell
	Targets            []domain.TargetCell
	Dependencies       []domain.DependencyCell
	ContainerTemplates map[domain.ContainerTemplateKey]domain.ContainerTemplate
	// WorkspaceCopy lists the workspace paths copied into the Cell directory.
	WorkspaceCopy  []string
	BeforeTerminal func() error
}

func (r cellCreationRunner) run(ctx context.Context, cells *CellSet) error {
	stages := []domain.CreationStage{domain.CreationStageSource, domain.CreationStageContainers, domain.CreationStageWorkspace}
	for _, stage := range stages {
		if err := r.runStage(ctx, stage); err != nil {
			rollbackErr := r.rollbackContainers(context.WithoutCancel(ctx), stage)
			return r.fail(ctx, cells, stage, errors.Join(err, rollbackErr))
		}
		if stage == domain.CreationStageWorkspace {
			if r.BeforeTerminal != nil {
				if err := r.BeforeTerminal(); err != nil {
					return r.fail(ctx, cells, stage, err)
				}
			}
			r.Group.FinishCreation()
		}
		saveCtx := ctx
		if stage == domain.CreationStageWorkspace && r.BeforeTerminal != nil {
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

func (r cellCreationRunner) runStage(ctx context.Context, stage domain.CreationStage) error {
	switch stage {
	case domain.CreationStageSource:
		return r.createSources(ctx)
	case domain.CreationStageContainers:
		resources := domain.BuildContainerResourcesService(*r.Group, r.Targets, r.Dependencies, r.ContainerTemplates)
		networks, err := r.Containers.CreateContainers(ctx, resources)
		if err != nil {
			return err
		}
		names := make(map[domain.ContainerTemplateKey]string, len(resources.Items))
		for _, item := range resources.Items {
			if item.Mode == domain.Target {
				names[domain.ContainerTemplateKey{Target: item.Target, Container: item.SourceContainer}] = item.Name
			}
		}
		for i := range r.Targets {
			for j := range r.Targets[i].Containers {
				container := r.Targets[i].Containers[j]
				name := names[domain.ContainerTemplateKey{Target: r.Targets[i].Name, Container: container.SourceContainer}]
				container.Network = append([]string(nil), networks[name]...)
			}
		}
		for i := range r.Dependencies {
			r.Dependencies[i].Container.Network = append([]string(nil), networks[r.Dependencies[i].Container.SourceContainer]...)
		}
		return nil
	case domain.CreationStageWorkspace:
		return r.Workspace.CreateWorkspace(ctx, domain.BuildWorkspaceResourceService(*r.Group, r.Commander.Workspace, r.Targets))
	default:
		return fmt.Errorf("unsupported creation stage %q", stage)
	}
}

// createSources creates the worktrees from the shallowest source path, then
// copies the workspace files over them. A CellGroup without worktrees has no
// Cell directory, so nothing is copied.
func (r cellCreationRunner) createSources(ctx context.Context) error {
	resources := domain.BuildSourceResourcesService(*r.Group, r.Targets)
	for _, resource := range resources {
		if err := r.Source.CreateSource(ctx, resource); err != nil {
			return err
		}
	}
	if len(resources) == 0 || len(r.WorkspaceCopy) == 0 {
		return nil
	}
	cellDirectory := domain.BuildCellResourceLayoutService(*r.Group, r.Targets).CellDirectory()
	return r.CellDirectory.CopyWorkspaceFiles(ctx, cellDirectory, r.WorkspaceCopy)
}

func (r cellCreationRunner) rollbackContainers(ctx context.Context, failedStage domain.CreationStage) error {
	if failedStage != domain.CreationStageWorkspace || r.Group.ResourceDrivers(r.Commander.Workspace.Driver).Container != domain.Docker {
		return nil
	}
	return ignoreNotFound(r.Containers.CleanContainers(ctx, domain.BuildContainerResourcesService(*r.Group, r.Targets, r.Dependencies, nil)))
}

func (r cellCreationRunner) cleanupUnpersistedStage(ctx context.Context, stage domain.CreationStage) error {
	if stage == domain.CreationStageWorkspace {
		return ignoreNotFound(r.Workspace.CleanWorkspace(ctx, r.Group.WorkspaceResource(r.Commander.Workspace)))
	}
	if stage == domain.CreationStageContainers {
		return ignoreNotFound(r.Containers.CleanContainers(ctx, domain.BuildContainerResourcesService(*r.Group, r.Targets, r.Dependencies, nil)))
	}
	return nil
}

func (r cellCreationRunner) fail(ctx context.Context, cells *CellSet, stage domain.CreationStage, createErr error) error {
	r.Group.FailCreation(stage, createErr)
	if err := r.save(context.WithoutCancel(ctx), cells); err != nil {
		return errors.Join(createErr, fmt.Errorf("save failed CellGroup: %w", err))
	}
	return createErr
}

func (r cellCreationRunner) save(ctx context.Context, cells *CellSet) error {
	if err := r.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		if err := latest.replaceGroup(*r.Group); err != nil {
			return CellSet{}, fmt.Errorf("CommanderCell %q not found", r.Group.Name().Value)
		}
		if err := latest.replaceCommander(*r.Commander); err != nil {
			return CellSet{}, fmt.Errorf("CommanderCell %q not found", r.Group.Name().Value)
		}
		for childIndex := range latest.Targets {
			if latest.Targets[childIndex].CellGroupID == r.Group.ID {
				latest.Targets[childIndex] = targetByID(r.Targets, latest.Targets[childIndex].ID)
			}
		}
		for childIndex := range latest.Dependencies {
			if latest.Dependencies[childIndex].CellGroupID == r.Group.ID {
				latest.Dependencies[childIndex] = dependencyByID(r.Dependencies, latest.Dependencies[childIndex].ID)
			}
		}
		return latest, nil
	}); err != nil {
		return err
	}
	return r.reload(ctx, cells)
}

// reload replaces the runner's CellGroup and CommanderCell with the committed
// snapshot. Only the state adapter advances the version, and unchanged rows keep
// theirs, so the next save must compare against what was actually stored.
func (r cellCreationRunner) reload(ctx context.Context, cells *CellSet) error {
	stored, err := r.Cells.LoadCells(ctx)
	if err != nil {
		return err
	}
	group, ok := stored.group(r.Group.ID)
	if !ok {
		return fmt.Errorf("CommanderCell %q not found", r.Group.Name().Value)
	}
	found := false
	for _, commander := range stored.Commanders {
		if commander.ID == r.Commander.ID {
			*r.Commander = commander
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("CommanderCell %q not found", r.Group.Name().Value)
	}
	*r.Group = group
	*cells = stored
	return nil
}

func targetByID(targets []domain.TargetCell, id string) domain.TargetCell {
	for _, target := range targets {
		if target.ID == id {
			return target
		}
	}
	return domain.TargetCell{}
}

func dependencyByID(dependencies []domain.DependencyCell, id string) domain.DependencyCell {
	for _, dependency := range dependencies {
		if dependency.ID == id {
			return dependency
		}
	}
	return domain.DependencyCell{}
}
