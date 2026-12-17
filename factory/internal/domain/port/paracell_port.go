package port

import "context"

type ParacellPort interface {
	StartTicket(ctx context.Context, issue string) error
	TicketWorkdir(issue string) string
	FinishTicket(ctx context.Context, issue string) error
	AbandonTicket(ctx context.Context, issue string) error
	DropTicket(ctx context.Context, issue string) error
}
