package service

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func EnsureTicketUniqueService(tickets []ticket.DevelopmentTicket, issue string) error {
	name := cell.NewCellName(issue)
	for _, t := range tickets {
		if !t.IsOpen() {
			continue
		}
		if t.Issue == issue {
			return fmt.Errorf("issue %s already has an open ticket (%s)", issue, t.Status)
		}
		if cell.NewCellName(t.Issue) == name {
			return fmt.Errorf("issue %s has the same cell name %q as the open ticket of issue %s", issue, name.Value, t.Issue)
		}
	}
	return nil
}
