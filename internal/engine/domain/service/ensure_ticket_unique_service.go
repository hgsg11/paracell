package service

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func EnsureTicketUniqueService(tickets []ticket.DevelopmentTicket, issue string) error {
	name := cell.NewCellName(issue)
	for _, t := range tickets {
		if t.Issue == issue {
			return fmt.Errorf("issue %s already has a ticket", issue)
		}
		if cell.NewCellName(t.Issue) == name {
			return fmt.Errorf("issue %s has the same cell name %q as the ticket of issue %s", issue, name, t.Issue)
		}
	}
	return nil
}
