package state

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/query"
)

var _ query.CellViewQuery = SQLiteCellAdapter{}

type cellViewRow struct {
	TicketID       string
	Issue          string
	Template       string
	CreationStatus string
	FailedStage    string
	LastError      string
	Status         string
}

func queryCellViewRows(ctx context.Context, queryer stateQueryer) ([]cellViewRow, error) {
	rows, err := queryer.QueryContext(ctx, `SELECT g.id, g.ticket_id, g.issue, g.template, g.creation_status, g.failed_stage, g.last_error, c.status
		FROM cell_groups g LEFT JOIN commander_cells c ON c.cell_group_id = g.id ORDER BY g.rowid`)
	if err != nil {
		return nil, fmt.Errorf("query cell views: %w", err)
	}
	defer rows.Close()
	var stored []cellViewRow
	for rows.Next() {
		var groupID string
		var status sql.NullString
		var row cellViewRow
		if err := rows.Scan(&groupID, &row.TicketID, &row.Issue, &row.Template, &row.CreationStatus, &row.FailedStage, &row.LastError, &status); err != nil {
			return nil, fmt.Errorf("scan cell view: %w", err)
		}
		if !status.Valid {
			return nil, fmt.Errorf("CellGroup %q has no CommanderCell", groupID)
		}
		row.Status = status.String
		stored = append(stored, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cell views: %w", err)
	}
	return stored, nil
}

func (a SQLiteCellAdapter) ListCellViews(ctx context.Context) ([]query.CellView, error) {
	db, err := a.open(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := queryCellViewRows(ctx, db)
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
		view, err := newCellView(row, tickets)
		if err != nil {
			return nil, err
		}
		view.PullRequests = numbers[row.TicketID]
		views = append(views, view)
	}
	return views, nil
}

func newCellView(row cellViewRow, tickets map[string]storedTicket) (query.CellView, error) {
	name := cell.NewCellName(row.Issue)
	view := query.CellView{
		Name: name, Label: name, Template: row.Template,
		Status:         row.Status,
		CreationStatus: row.CreationStatus,
	}
	if stored, ok := tickets[row.TicketID]; ok && row.TicketID != "" {
		view.Label, view.Progress = stored.Title, stored.Status
		status, err := ticket.NewTicketStatus(stored.Status)
		if err != nil {
			return query.CellView{}, fmt.Errorf("ticket %q: %w", stored.ID, err)
		}
		view.Finished = status.IsTerminal()
	}
	if row.CreationStatus == string(cell.CreationFailed) {
		view.FailedStage, view.LastError = row.FailedStage, row.LastError
	}
	return view, nil
}
