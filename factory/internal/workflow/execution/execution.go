package execution

import "context"

type RunningTicketsPort interface {
	RunningTickets(ctx context.Context) ([]string, error)
}
