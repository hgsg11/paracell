package usecase

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/agent"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type ConfigPort interface {
	Load(ctx context.Context) (template.Templates, error)
}

type InitConfigPort interface {
	ConfigExists(ctx context.Context) (bool, error)
	SaveConfig(ctx context.Context, cfg template.Templates) error
}

type CellInitializer interface {
	Initialize(context.Context) error
}

type AgentHookPort interface {
	InstallStatusHooks(ctx context.Context, hooks []agent.AgentStatusHook) error
}

type CellPort interface {
	LoadCells(context.Context) (CellSet, error)
	UpdateCells(context.Context, func(CellSet) (CellSet, error)) error
}

type CellSet struct {
	Groups       []cell.CellGroup
	Commanders   []cell.CommanderCell
	Targets      []cell.TargetCell
	Dependencies []cell.DependencyCell
	Tickets      []ticket.DevelopmentTicket
	Plans        plan.Plans
	QueueEntries []queue.QueueEntry
}

func NewCellSet(groups []cell.CellGroup, commanders []cell.CommanderCell, targets []cell.TargetCell, dependencies []cell.DependencyCell) CellSet {
	return CellSet{
		Groups:       append([]cell.CellGroup(nil), groups...),
		Commanders:   append([]cell.CommanderCell(nil), commanders...),
		Targets:      append([]cell.TargetCell(nil), targets...),
		Dependencies: append([]cell.DependencyCell(nil), dependencies...),
	}
}

func (s CellSet) group(id string) (cell.CellGroup, bool) {
	for _, group := range s.Groups {
		if group.ID() == id {
			return group, true
		}
	}
	return cell.CellGroup{}, false
}

func (s CellSet) resolve(identifier string) (cell.CommanderCell, cell.CellGroup, error) {
	commander, ok := cell.ResolveCommanderCellService(s.Groups, s.Commanders, identifier)
	if !ok {
		return cell.CommanderCell{}, cell.CellGroup{}, fmt.Errorf("cell %q not found", identifier)
	}
	group, ok := s.group(commander.CellGroupID())
	if !ok {
		return cell.CommanderCell{}, cell.CellGroup{}, fmt.Errorf("cell %q not found", identifier)
	}
	return commander, group, nil
}

func (s CellSet) cellByGroupID(id string) (cell.CommanderCell, cell.CellGroup, error) {
	group, ok := s.group(id)
	if ok {
		for _, commander := range s.Commanders {
			if commander.CellGroupID() == id {
				return commander, group, nil
			}
		}
	}
	return cell.CommanderCell{}, cell.CellGroup{}, fmt.Errorf("cell group %q not found", id)
}

func (s *CellSet) removeTicket(ticketID string) {
	s.Tickets = ticket.WithoutTicket(s.Tickets, ticketID)
	s.QueueEntries = queue.WithoutTicketEntry(s.QueueEntries, ticketID)
}

func (s *CellSet) removeCellGroup(groupID string) {
	groups := make([]cell.CellGroup, 0, len(s.Groups))
	for _, current := range s.Groups {
		if current.ID() != groupID {
			groups = append(groups, current)
		}
	}
	commanders := make([]cell.CommanderCell, 0, len(s.Commanders))
	for _, current := range s.Commanders {
		if current.CellGroupID() != groupID {
			commanders = append(commanders, current)
		}
	}
	targets := make([]cell.TargetCell, 0, len(s.Targets))
	for _, target := range s.Targets {
		if target.CellGroupID() != groupID {
			targets = append(targets, target)
		}
	}
	dependencies := make([]cell.DependencyCell, 0, len(s.Dependencies))
	for _, dependency := range s.Dependencies {
		if dependency.CellGroupID() != groupID {
			dependencies = append(dependencies, dependency)
		}
	}
	s.Groups, s.Commanders, s.Targets, s.Dependencies = groups, commanders, targets, dependencies
}

func (s CellSet) ticketIssues(plans []plan.Plan) ([]string, error) {
	issues := make([]string, 0, len(plans))
	for _, p := range plans {
		found, ok := ticket.FindTicket(s.Tickets, p.TicketID)
		if !ok {
			return nil, fmt.Errorf("ticket %q of plan: %w", p.TicketID, domain.ErrNotFound)
		}
		issues = append(issues, found.Issue)
	}
	return issues, nil
}

func (s CellSet) replaceCommander(commander cell.CommanderCell) error {
	for i := range s.Commanders {
		if s.Commanders[i].ID() == commander.ID() {
			s.Commanders[i] = commander
			return nil
		}
	}
	return fmt.Errorf("CommanderCell %q not found", commander.ID())
}

func (s CellSet) commander(id string) (cell.CommanderCell, bool) {
	for _, commander := range s.Commanders {
		if commander.ID() == id {
			return commander, true
		}
	}
	return cell.CommanderCell{}, false
}

func (s CellSet) target(id string) (cell.TargetCell, bool) {
	for _, target := range s.Targets {
		if target.ID() == id {
			return target, true
		}
	}
	return cell.TargetCell{}, false
}

func (s CellSet) dependency(id string) (cell.DependencyCell, bool) {
	for _, dependency := range s.Dependencies {
		if dependency.ID() == id {
			return dependency, true
		}
	}
	return cell.DependencyCell{}, false
}

func (s CellSet) replaceTarget(target cell.TargetCell) error {
	for i := range s.Targets {
		if s.Targets[i].ID() == target.ID() {
			s.Targets[i] = target
			return nil
		}
	}
	return fmt.Errorf("TargetCell %q not found", target.ID())
}

func (s CellSet) replaceDependency(dependency cell.DependencyCell) error {
	for i := range s.Dependencies {
		if s.Dependencies[i].ID() == dependency.ID() {
			s.Dependencies[i] = dependency
			return nil
		}
	}
	return fmt.Errorf("DependencyCell %q not found", dependency.ID())
}

func (s CellSet) replaceGroup(group cell.CellGroup) error {
	for i := range s.Groups {
		if s.Groups[i].ID() == group.ID() {
			s.Groups[i] = group
			return nil
		}
	}
	return fmt.Errorf("CellGroup %q not found", group.ID())
}

type SourcePort interface {
	CreateSource(context.Context, cell.SourceResource) error
	CleanSource(context.Context, cell.SourceResource) error
}

type CellDirectoryPort interface {
	CopyWorkspaceFiles(ctx context.Context, cellDirectory string, paths []string) error
	RemoveCellDirectory(ctx context.Context, cellDirectory string) error
}

type WorkspaceFilePort interface {
	ExistingPaths(ctx context.Context, paths []plan.WorkspacePath) (plan.ExistingPaths, error)
	DeclaredPaths(ctx context.Context, issue string) (modify []string, create []string, err error)
}

type ContainerPort interface {
	CreateContainers(context.Context, cell.ContainerResources) (map[string][]string, error)
	CleanContainers(context.Context, cell.ContainerResources) error
}

type WorkspacePort interface {
	CreateWorkspace(context.Context, cell.WorkspaceResource) error
	CleanWorkspace(context.Context, cell.WorkspaceResource) error
	EnterCommand(context.Context, cell.WorkspaceResource) (*exec.Cmd, error)
	EnterWorkspace(context.Context, cell.WorkspaceResource) error
	EnterRootWorkspace(context.Context, string) error
	ExitWorkspace(context.Context) error
}

type CellCommandPort interface {
	RunInCell(ctx context.Context, resource cell.WorkspaceResource, command []string) (exitCode int, started bool, err error)
}

type Notifier interface {
	NotifyReady(ctx context.Context, resource cell.WorkspaceResource, message string) error
}

type NotificationProviderFactory interface {
	Notification(driver string) (Notifier, error)
}

type SourceProviderFactory interface {
	Source(driver string) (SourcePort, error)
}

type ContainerProviderFactory interface {
	Container(driver string) (ContainerPort, error)
}

type WorkspaceProviderFactory interface {
	Workspace(driver string) (WorkspacePort, error)
}

type IDGenerator interface {
	NewID() string
}
