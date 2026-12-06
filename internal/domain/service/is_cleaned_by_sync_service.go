package service

import (
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func IsCleanedBySyncService(group cell.CellGroup, tickets []ticket.DevelopmentTicket) bool {
	t, ok := ticket.FindTicket(tickets, group.TicketID())
	return ok && t.Status == ticket.Merged
}
