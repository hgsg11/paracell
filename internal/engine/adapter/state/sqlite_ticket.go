package state

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

var ticketSchema = []string{
	`CREATE TABLE IF NOT EXISTS tickets (
		id TEXT PRIMARY KEY,
		issue TEXT NOT NULL,
		title TEXT NOT NULL,
		version INTEGER NOT NULL
	)`,
}

type storedTicket struct {
	ID      string
	Issue   string
	Title   string
	Version uint64
}

func queryTickets(ctx context.Context, queryer stateQueryer) ([]storedTicket, error) {
	rows, err := queryer.QueryContext(ctx, "SELECT id, issue, title, version FROM tickets ORDER BY rowid")
	if err != nil {
		return nil, fmt.Errorf("query tickets: %w", err)
	}
	defer rows.Close()
	var stored []storedTicket
	for rows.Next() {
		var row storedTicket
		if err := rows.Scan(&row.ID, &row.Issue, &row.Title, &row.Version); err != nil {
			return nil, fmt.Errorf("scan ticket: %w", err)
		}
		stored = append(stored, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tickets: %w", err)
	}
	return stored, nil
}

func loadTickets(ctx context.Context, queryer stateQueryer) ([]ticket.DevelopmentTicket, error) {
	stored, err := queryTickets(ctx, queryer)
	if err != nil {
		return nil, err
	}
	tickets := make([]ticket.DevelopmentTicket, 0, len(stored))
	for _, row := range stored {
		restored, err := ticket.DevelopmentTicketFactory{}.Restore(row.ID, row.Issue, row.Title, row.Version)
		if err != nil {
			return nil, err
		}
		tickets = append(tickets, restored)
	}
	return tickets, nil
}

func applyTicketChanges(ctx context.Context, execer stateExecer, current []ticket.DevelopmentTicket, next []ticket.DevelopmentTicket) error {
	currentByID := make(map[string]ticket.DevelopmentTicket, len(current))
	for _, t := range current {
		currentByID[t.ID] = t
	}
	nextByID := make(map[string]struct{}, len(next))
	for _, t := range next {
		nextByID[t.ID] = struct{}{}
	}
	for _, t := range current {
		if _, exists := nextByID[t.ID]; exists {
			continue
		}
		result, err := execer.ExecContext(ctx, "DELETE FROM tickets WHERE id = ? AND version = ?", t.ID, t.Version)
		if err != nil {
			return fmt.Errorf("delete ticket of issue %s: %w", t.Issue, err)
		}
		if err := requireVersionedRow(result, "delete", "ticket", t.ID, t.Version); err != nil {
			return err
		}
	}
	for _, t := range next {
		stored, exists := currentByID[t.ID]
		if !exists {
			if t.Version != 0 {
				return fmt.Errorf("new ticket %q must not have a version, found %d", t.ID, t.Version)
			}
			if _, err := execer.ExecContext(ctx, "INSERT INTO tickets (id, issue, title, version) VALUES (?, ?, ?, 1)",
				t.ID, t.Issue, t.Title); err != nil {
				return fmt.Errorf("insert ticket of issue %s: %w", t.Issue, err)
			}
			continue
		}
		if stored == t {
			continue
		}
		result, err := execer.ExecContext(ctx, "UPDATE tickets SET issue = ?, title = ?, version = version + 1 WHERE id = ? AND version = ?",
			t.Issue, t.Title, t.ID, t.Version)
		if err != nil {
			return fmt.Errorf("update ticket of issue %s: %w", t.Issue, err)
		}
		if err := requireVersionedRow(result, "update", "ticket", t.ID, t.Version); err != nil {
			return err
		}
	}
	return nil
}
