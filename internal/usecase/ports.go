package usecase

import (
	"context"
	"fmt"
	"os/exec"
	"time"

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

// AgentHookPort installs the status hooks and the allowed commands into an
// agent's configuration, adding only what is not installed yet.
type AgentHookPort interface {
	InstallStatusHooks(ctx context.Context, hooks []agent.AgentStatusHook) error
	// AllowCommands lets the agent run each command, with any arguments,
	// without asking the user.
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

// group returns the CellGroup with the given ID.
func (s CellSet) group(id string) (cell.CellGroup, bool) {
	for _, group := range s.Groups {
		if group.ID == id {
			return group, true
		}
	}
	return cell.CellGroup{}, false
}

// resolve finds a CommanderCell and its CellGroup by a user-facing identifier.
func (s CellSet) resolve(identifier string) (cell.CommanderCell, cell.CellGroup, error) {
	commander, ok := cell.ResolveCommanderCellService(s.Groups, s.Commanders, identifier)
	if !ok {
		return cell.CommanderCell{}, cell.CellGroup{}, fmt.Errorf("cell %q not found", identifier)
	}
	group, ok := s.group(commander.CellGroupID)
	if !ok {
		return cell.CommanderCell{}, cell.CellGroup{}, fmt.Errorf("cell %q not found", identifier)
	}
	return commander, group, nil
}

// cellByGroupID finds a CommanderCell and its CellGroup by the exact CellGroup ID.
func (s CellSet) cellByGroupID(id string) (cell.CommanderCell, cell.CellGroup, error) {
	group, ok := s.group(id)
	if ok {
		for _, commander := range s.Commanders {
			if commander.CellGroupID == id {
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

// replaceReview replaces the Review that has the same ID.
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
	if group.TicketID == "" {
		return ticket.DevelopmentTicket{}, fmt.Errorf("cell %s was forked without a ticket", group.Name().Value)
	}
	found, ok := ticket.FindTicket(s.Tickets, group.TicketID)
	if !ok {
		return ticket.DevelopmentTicket{}, fmt.Errorf("ticket %q of cell %s: %w", group.TicketID, group.Name().Value, domain.ErrNotFound)
	}
	return found, nil
}

func (s CellSet) ticketGroup(ticketID string) (cell.CellGroup, bool) {
	for _, group := range s.Groups {
		if ticketID != "" && group.TicketID == ticketID {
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

// replaceCommander replaces the CommanderCell that has the same ID.
func (s CellSet) replaceCommander(commander cell.CommanderCell) error {
	for i := range s.Commanders {
		if s.Commanders[i].ID == commander.ID {
			s.Commanders[i] = commander
			return nil
		}
	}
	return fmt.Errorf("CommanderCell %q not found", commander.ID)
}

// replaceGroup replaces the CellGroup that has the same ID.
func (s CellSet) replaceGroup(group cell.CellGroup) error {
	for i := range s.Groups {
		if s.Groups[i].ID == group.ID {
			s.Groups[i] = group
			return nil
		}
	}
	return fmt.Errorf("CellGroup %q not found", group.ID)
}

type SourcePort interface {
	CreateSource(context.Context, cell.SourceResource) error
	CleanSource(context.Context, cell.SourceResource) error
}

// CellDirectoryPort manages the Cell directory apart from its worktrees. The
// Cell directory is relative to the project root.
type CellDirectoryPort interface {
	// CopyWorkspaceFiles copies the workspace paths to the same paths in the Cell directory.
	CopyWorkspaceFiles(ctx context.Context, cellDirectory string, paths []string) error
	// RemoveCellDirectory removes the Cell directory and everything left in it.
	RemoveCellDirectory(ctx context.Context, cellDirectory string) error
}

type WorkspaceFilePort interface {
	ExistingPaths(ctx context.Context, paths []plan.WorkspacePath) (plan.ExistingPaths, error)
	ReadFile(ctx context.Context, path plan.WorkspacePath) (content string, exists bool, err error)
}

type ContainerPort interface {
	CreateContainers(context.Context, cell.ContainerResources) (map[string][]string, error)
	CleanContainers(context.Context, cell.ContainerResources) error
}

type WorkspacePort interface {
	CreateWorkspace(context.Context, cell.WorkspaceResource) error
	CleanWorkspace(context.Context, cell.WorkspaceResource) error
	// EnterCommand prepares the cell session and returns the command that moves this terminal to it.
	EnterCommand(context.Context, cell.WorkspaceResource) (*exec.Cmd, error)
	EnterWorkspace(context.Context, cell.WorkspaceResource) error
	EnterRootWorkspace(context.Context, string) error
	ExitWorkspace(context.Context) error
}

type Notifier interface {
	NotifyReady(ctx context.Context, resource cell.WorkspaceResource, message string) error
}

type NotificationProviderFactory interface {
	Notification(driver template.NotificationDriverType) (Notifier, error)
}

type SourceProviderFactory interface {
	Source(driver template.SourceDriverType) (SourcePort, error)
}

type ContainerProviderFactory interface {
	Container(driver template.ContainerDriverType) (ContainerPort, error)
}

type WorkspaceProviderFactory interface {
	Workspace(driver template.WorkspaceDriverType) (WorkspacePort, error)
}

// SourceChanges is what a worktree holds that its pull request does not see yet.
type SourceChanges struct {
	// Uncommitted is true when the worktree has changes that are not committed.
	Uncommitted bool
	// Committed is true when the branch has commits that the base does not.
	Committed bool
}

// ReviewEventKind tells a submitted review from a plain comment.
type ReviewEventKind string

const (
	ReviewEventReview  ReviewEventKind = "review"
	ReviewEventComment ReviewEventKind = "comment"
)

// ReviewVerdict is the verdict a submitted review carries.
type ReviewVerdict string

const (
	VerdictApproved         ReviewVerdict = "approved"
	VerdictChangesRequested ReviewVerdict = "changes_requested"
	VerdictCommented        ReviewVerdict = "commented"
)

// ReviewEvent is one review or comment written on a pull request.
type ReviewEvent struct {
	Kind ReviewEventKind
	// Verdict is set only for a review.
	Verdict ReviewVerdict
	At      time.Time
}

// PullRequestReport is the current state of one pull request and every review
// and comment written on it.
type PullRequestReport struct {
	Status review.PullRequestStatus
	Events []ReviewEvent
}

// MergeMethod is how a pull request is merged into its base.
type MergeMethod string

const (
	MergeCommit MergeMethod = "merge"
	MergeSquash MergeMethod = "squash"
	MergeRebase MergeMethod = "rebase"
)

// ReviewPort pushes the branch of a worktree and follows its pull request on
// the review provider. Provider details, such as the base branch name or the
// ticket closing syntax, stay inside the adapter.
type ReviewPort interface {
	InspectSource(ctx context.Context, source cell.SourceResource) (SourceChanges, error)
	Push(ctx context.Context, source cell.SourceResource) error
	// OpenPullRequest opens a pull request from the branch, or returns the open
	// one, and returns its number. The body gets the reference that closes issue.
	OpenPullRequest(ctx context.Context, source cell.SourceResource, issue string, title string, body string) (string, error)
	PullRequest(ctx context.Context, source cell.SourceResource, number string) (PullRequestReport, error)
	MergePullRequest(ctx context.Context, source cell.SourceResource, number string, method MergeMethod) error
}

type ReviewProviderFactory interface {
	Review(driver template.ReviewDriverType) (ReviewPort, error)
}

type IDGenerator interface {
	NewID() string
}
