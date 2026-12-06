package service

import (
	"sort"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func SelectStartableTicketsService(tickets []ticket.DevelopmentTicket, groups []cell.CellGroup, plans plan.Plans) []ticket.DevelopmentTicket {
	type candidate struct {
		ticket   ticket.DevelopmentTicket
		sequence uint64
	}
	var candidates []candidate
	for _, t := range tickets {
		if IsTicketStartedService(t, groups) || !plans.IsStartable(t.ID) {
			continue
		}
		item, _ := plans.Plan(t.ID)
		candidates = append(candidates, candidate{ticket: t, sequence: item.Sequence})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].sequence < candidates[j].sequence })
	startable := make([]ticket.DevelopmentTicket, 0, len(candidates))
	for _, c := range candidates {
		startable = append(startable, c.ticket)
	}
	return startable
}
