package usecase

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/agent"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/domain/ticket"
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
	AllowCommands(ctx context.Context, commands []string) error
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
	Reviews      []review.Review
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

func (s CellSet) review(ticketID string) (review.Review, bool) {
	for _, r := range s.Reviews {
		if r.TicketID == ticketID {
			return r, true
		}
	}
	return review.Review{}, false
}

func (s CellSet) replaceReview(r review.Review) error {
	for i := range s.Reviews {
		if s.Reviews[i].ID == r.ID {
			s.Reviews[i] = r
			return nil
		}
	}
	return fmt.Errorf("review %q: %w", r.ID, domain.ErrNotFound)
}

func (s *CellSet) removeReview(ticketID string) {
	s.Reviews = review.WithoutTicketReview(s.Reviews, ticketID)
}

func (s CellSet) groupTicket(group cell.CellGroup) (ticket.DevelopmentTicket, error) {
	if group.TicketID() == "" {
		return ticket.DevelopmentTicket{}, fmt.Errorf("cell %s was forked without a ticket", group.Name())
	}
	found, ok := ticket.FindTicket(s.Tickets, group.TicketID())
	if !ok {
		return ticket.DevelopmentTicket{}, fmt.Errorf("ticket %q of cell %s: %w", group.TicketID(), group.Name(), domain.ErrNotFound)
	}
	return found, nil
}

func (s CellSet) ticketGroup(ticketID string) (cell.CellGroup, bool) {
	for _, group := range s.Groups {
		if ticketID != "" && group.TicketID() == ticketID {
			return group, true
		}
	}
	return cell.CellGroup{}, false
}

func (s CellSet) openTicket(issue string) (ticket.DevelopmentTicket, bool) {
	for _, t := range s.Tickets {
		if t.Issue == issue && t.IsOpen() {
			return t, true
		}
	}
	return ticket.DevelopmentTicket{}, false
}

func (s CellSet) replaceTicket(t ticket.DevelopmentTicket) error {
	for i := range s.Tickets {
		if s.Tickets[i].ID == t.ID {
			s.Tickets[i] = t
			return nil
		}
	}
	return fmt.Errorf("ticket %q: %w", t.ID, domain.ErrNotFound)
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

type PullRequestReport struct {
	Status review.PullRequestStatus
	Events []review.Event
	URL    string
}

type MergeMethod string

const (
	MergeCommit MergeMethod = "merge"
	MergeSquash MergeMethod = "squash"
	MergeRebase MergeMethod = "rebase"
)

type ReviewPort interface {
	InspectSource(ctx context.Context, source cell.SourceResource) (review.WorktreeChanges, error)
	Push(ctx context.Context, source cell.SourceResource) error
	OpenPullRequest(ctx context.Context, source cell.SourceResource, issue string, title string, body string) (string, error)
	PullRequest(ctx context.Context, source cell.SourceResource, number string) (PullRequestReport, error)
	MergePullRequest(ctx context.Context, source cell.SourceResource, number string, method MergeMethod) error
}

type ReviewProgressPort interface {
	PullRequestOpened(targetName string, number string)
	PullRequestsPushed(pullRequests []review.PullRequestRef)
	ReviewWaiting()
}

type ReviewProviderFactory interface {
	Review(driver template.ReviewDriverType) (ReviewPort, error)
}

type IDGenerator interface {
	NewID() string
}
