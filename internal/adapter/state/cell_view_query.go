package state

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/query"
)

var _ query.CellViewQuery = SQLiteCellAdapter{}

func (a SQLiteCellAdapter) ListCellViews(ctx context.Context) ([]query.CellView, error) {
	db, err := a.open(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := queryRows(ctx, db)
	if err != nil {
		return nil, err
	}
	numbers, err := pullRequestNumbersByTicket(ctx, db)
	if err != nil {
		return nil, err
	}
	stored, err := queryTickets(ctx, db)
	if err != nil {
		return nil, err
	}
	tickets := make(map[string]storedTicket, len(stored))
	for _, row := range stored {
		tickets[row.ID] = row
	}
	views := make([]query.CellView, 0, len(rows))
	for _, row := range rows {
		view, err := newCellView(row.Record, tickets)
		if err != nil {
			return nil, err
		}
		view.PullRequests = numbers[row.Record.CellGroup.TicketID]
		views = append(views, view)
	}
	return views, nil
}

func newCellView(record cellRecord, tickets map[string]storedTicket) (query.CellView, error) {
	group := record.CellGroup
	name := cell.NewCellName(group.Issue).Value
	view := query.CellView{
		Name: name, Label: name, Template: group.Template,
		Status:         record.Commander.Status,
		CreationStatus: group.Creation.Status,
	}
	if stored, ok := tickets[group.TicketID]; ok && group.TicketID != "" {
		view.Label, view.Progress = stored.Title, stored.Status
		status, err := ticket.NewTicketStatus(stored.Status)
		if err != nil {
			return query.CellView{}, fmt.Errorf("ticket %q: %w", stored.ID, err)
		}
		view.Finished = status.IsTerminal()
	}
	if group.Creation.Status == string(cell.CreationFailed) {
		view.FailedStage, view.LastError = group.Creation.FailedStage, group.Creation.LastError
	}
	return view, nil
}
