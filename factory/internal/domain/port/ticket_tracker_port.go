package port

import "context"

type TicketTrackerPort interface {
	ReadyTickets(ctx context.Context, running []string) ([]string, error)
	WaitingTickets(ctx context.Context, running []string) ([]string, error)
	StartedTickets(ctx context.Context, running []string) ([]string, error)
	WithdrawnTickets(ctx context.Context, running []string) ([]string, error)
	NotPlannedTickets(ctx context.Context, running []string) ([]string, error)
	NotPlannedCards(ctx context.Context, running []string) ([]string, error)
	HasFailure(ctx context.Context, issue string) (bool, error)
	MarkQueued(ctx context.Context, issue string) error
	MarkImplementing(ctx context.Context, issue string) error
	MarkInReview(ctx context.Context, issue string) error
	MarkDone(ctx context.Context, issue string) error
	MarkNotPlanned(ctx context.Context, issue string) error
	ReportFailure(ctx context.Context, issue string, message string) error
}
