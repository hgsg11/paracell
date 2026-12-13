package port

import (
	"context"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
)

type EnginePort interface {
	QueuedTickets(ctx context.Context) (ticket.RegisteredTickets, error)
	StartTicket(ctx context.Context, issue string) (ticket.StartResult, error)
	TicketWorkdir(ctx context.Context, issue string) (string, error)
	FinishTicket(ctx context.Context, issue string) error
	AbandonTicket(ctx context.Context, issue string) (ticket.AbandonResult, error)
	DropTicket(ctx context.Context, issue string) error
}

type TicketBoardPort interface {
	BoardIssues(ctx context.Context) (ticket.Issues, error)
	IssueLabels(ctx context.Context, issue string) (ticket.Labels, error)
	MoveCard(ctx context.Context, issue string, column string) error
	ReportFailure(ctx context.Context, issue string, stage string, message string) error
}

type TicketSourcePort interface {
	FindPullRequest(ctx context.Context, workdir string) (PullRequestLookup, error)
	PullRequestReport(ctx context.Context, number int) (PullRequestReport, error)
}

type PullRequestLookup struct {
	Found  bool
	Number int
}

type PullRequestReport struct {
	State    string
	Feedback []ticket.Feedback
}

type AgentPort interface {
	QueueTicket(ctx context.Context, issue string) (ticket.QueueReport, error)
	Implement(ctx context.Context, request ImplementRequest) error
	Resume(ctx context.Context, request ResumeRequest) error
}

type ImplementRequest struct {
	Workdir   string
	Issue     string
	Model     string
	SessionID string
	Attempt   int32
}

type ResumeRequest struct {
	Workdir      string
	Issue        string
	Model        string
	SessionID    string
	Instructions []string
	Feedback     []ticket.Feedback
}

type EventPort interface {
	Deliver(ctx context.Context, delivery Delivery) error
}

type Event struct {
	Name  string
	Issue string
}

type Delivery struct {
	WorkflowID   string
	WorkflowType string
	Signal       string
	Event        Event
}
