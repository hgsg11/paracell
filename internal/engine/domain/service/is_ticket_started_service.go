package service

import (
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func IsTicketStartedService(t ticket.DevelopmentTicket, groups []cell.CellGroup) bool {
	_, ok := cell.FindTicketGroup(groups, t.ID)
	return ok
}
