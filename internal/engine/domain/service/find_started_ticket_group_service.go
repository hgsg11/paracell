package service

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func FindStartedTicketGroupService(tickets []ticket.DevelopmentTicket, groups []cell.CellGroup, issue string) (cell.CellGroup, error) {
	found, ok := ticket.FindIssueTicket(tickets, issue)
	if !ok {
		return cell.CellGroup{}, fmt.Errorf("issue %s is not queued: %w", issue, domain.ErrNotFound)
	}
	group, ok := cell.FindTicketGroup(groups, found.ID)
	if !ok {
		return cell.CellGroup{}, fmt.Errorf("issue %s is not started: %w", issue, domain.ErrNotFound)
	}
	if !group.Creation().IsReady() {
		return cell.CellGroup{}, fmt.Errorf("cell %s of issue %s is not ready: its creation is %s", group.Name(), issue, group.Creation().Status())
	}
	return group, nil
}
