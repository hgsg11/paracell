package state

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/query"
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
	rows, err := queryCellViewRows(ctx, tx)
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
	tickets := make(map[string]storedTicket, len(stored))
	for _, row := range stored {
		tickets[row.ID] = row
	}
	cellsByTicket := make(map[string]*query.CellView, len(rows))
	var unticketed []*query.CellView
	for _, row := range rows {
		cellView := newCellView(row, tickets)
		if _, ok := tickets[row.TicketID]; !ok {
			unticketed = append(unticketed, &cellView)
			continue
		}
		cellsByTicket[row.TicketID] = &cellView
	}
	views := make([]query.TicketView, 0, len(stored)+len(unticketed))
	for _, row := range stored {
		cellView := cellsByTicket[row.ID]
		view := query.TicketView{Issue: row.Issue, Title: row.Title, Cell: cellView}
		if cellView == nil {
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
