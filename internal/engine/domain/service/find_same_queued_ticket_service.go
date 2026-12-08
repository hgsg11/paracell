package service

import (
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func FindSameQueuedTicketService(tickets []ticket.DevelopmentTicket, plans plan.Plans, entries []queue.QueueEntry, requested ticket.DevelopmentTicket, declared plan.Plan, request queue.ForkRequest) (ticket.DevelopmentTicket, bool, error) {
	queued, ok := ticket.FindIssueTicket(tickets, requested.Issue)
	if !ok || queued.Title != requested.Title {
		return ticket.DevelopmentTicket{}, false, nil
	}
	queuedPlan, ok := plans.Plan(queued.ID)
	if !ok || !queuedPlan.HasSamePaths(declared) {
		return ticket.DevelopmentTicket{}, false, nil
	}
	entry, err := queue.FindTicketEntry(entries, queued.ID)
	if err != nil {
		return ticket.DevelopmentTicket{}, false, err
	}
	if entry.Request != request {
		return ticket.DevelopmentTicket{}, false, nil
	}
	return queued, true, nil
}
