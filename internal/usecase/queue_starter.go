package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/service"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type QueueStartFailure struct {
	Ticket ticket.DevelopmentTicket
	Err    error
}

// queueStarter forks the queued entries that no longer wait for anyone. Only
// paracell sync uses it, so a Cell is never created from inside another Cell.
type queueStarter struct {
	Cells CellPort
	Fork  ForkCellUseCase
}

func (s queueStarter) StartReleased(ctx context.Context) ([]ticket.DevelopmentTicket, []QueueStartFailure, error) {
	set, err := s.Cells.LoadCells(ctx)
	if err != nil {
		return nil, nil, err
	}
	var started []ticket.DevelopmentTicket
	var failures []QueueStartFailure
	for _, waiting := range service.SelectStartableTicketsService(set.Tickets, set.Groups, set.Plans) {
		entry, err := queue.FindTicketEntry(set.QueueEntries, waiting.ID)
		if err != nil {
			failures = append(failures, QueueStartFailure{Ticket: waiting, Err: err})
			continue
		}
		if _, err := s.Fork.Execute(ctx, ForkCellInput{
			Issue: waiting.Issue, Template: entry.Request.Template, Prefix: entry.Request.Prefix,
			Command: entry.Request.Command, TicketID: waiting.ID,
		}); err != nil {
			failures = append(failures, QueueStartFailure{Ticket: waiting, Err: err})
			continue
		}
		started = append(started, waiting)
	}
	return started, failures, nil
}

func joinStartFailures(failures []QueueStartFailure) error {
	var err error
	for _, failure := range failures {
		err = errors.Join(err, fmt.Errorf("start queued cell %q: %w", failure.Ticket.Issue, failure.Err))
	}
	return err
}
