package state

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/query"
)

var _ query.TicketViewQuery = SQLiteCellAdapter{}

func (a SQLiteCellAdapter) ListTicketViews(ctx context.Context) ([]query.TicketView, error) {
	db, err := a.open(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin ticket view read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := queryRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	stored, err := queryTickets(ctx, tx)
	if err != nil {
		return nil, err
	}
	plans, err := loadPlans(ctx, tx)
	if err != nil {
		return nil, err
	}
	numbers, err := pullRequestNumbersByTicket(ctx, tx)
	if err != nil {
		return nil, err
	}
	tickets := make(map[string]storedTicket, len(stored))
	for _, row := range stored {
		tickets[row.ID] = row
	}
	cellsByTicket := make(map[string]*query.CellView, len(rows))
	var unticketed []*query.CellView
	for _, row := range rows {
		cellView, err := newCellView(row.Record, tickets)
		if err != nil {
			return nil, err
		}
		ticketID := row.Record.CellGroup.TicketID
		if ticketID == "" {
			unticketed = append(unticketed, &cellView)
			continue
		}
		if _, ok := tickets[ticketID]; !ok {
			return nil, fmt.Errorf("ticket %q of cell %q: %w", ticketID, cellView.Name, domain.ErrNotFound)
		}
		cellView.PullRequests = numbers[ticketID]
		cellsByTicket[ticketID] = &cellView
	}
	views := make([]query.TicketView, 0, len(stored)+len(unticketed))
	for _, row := range stored {
		status, err := ticket.NewTicketStatus(row.Status)
		if err != nil {
			return nil, fmt.Errorf("ticket %q: %w", row.ID, err)
		}
		cellView := cellsByTicket[row.ID]
		if status.IsTerminal() && cellView == nil {
			continue
		}
		view := query.TicketView{Issue: row.Issue, Title: row.Title, Status: row.Status, Finished: status.IsTerminal(), Cell: cellView}
		if status == ticket.Waiting {
			for _, blocker := range plans.Blockers(row.ID) {
				blocking, ok := tickets[blocker.TicketID]
				if !ok {
					return nil, fmt.Errorf("ticket %q of plan blocking ticket %q: %w", blocker.TicketID, row.ID, domain.ErrNotFound)
				}
				view.BlockedBy = append(view.BlockedBy, blocking.Issue)
			}
		}
		views = append(views, view)
	}
	for _, cellView := range unticketed {
		views = append(views, query.TicketView{Cell: cellView})
	}
	return views, nil
}
