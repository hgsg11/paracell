package service

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func EnsureCellCleanableService(group cell.CellGroup, tickets []ticket.DevelopmentTicket) error {
	t, ok := ticket.FindTicket(tickets, group.TicketID)
	if !ok || t.Status.IsTerminal() {
		return nil
	}
	return fmt.Errorf("cell %s cannot be cleaned: its ticket is %s, not merged or excluded", group.Name().Value, t.Status)
}
