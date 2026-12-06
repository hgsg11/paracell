package state

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
)

var queueSchema = []string{
	`CREATE TABLE IF NOT EXISTS queue_entries (
		id TEXT PRIMARY KEY,
		ticket_id TEXT NOT NULL UNIQUE,
		template TEXT NOT NULL,
		prefix TEXT NOT NULL,
		command TEXT NOT NULL,
		version INTEGER NOT NULL
	)`,
}

func loadQueueEntries(ctx context.Context, queryer stateQueryer) ([]queue.QueueEntry, error) {
	rows, err := queryer.QueryContext(ctx, "SELECT id, ticket_id, template, prefix, command, version FROM queue_entries ORDER BY rowid")
	if err != nil {
		return nil, fmt.Errorf("query queue entries: %w", err)
	}
	defer rows.Close()
	var entries []queue.QueueEntry
	for rows.Next() {
		var id, ticketID, template, prefix, command string
		var version uint64
		if err := rows.Scan(&id, &ticketID, &template, &prefix, &command, &version); err != nil {
			return nil, fmt.Errorf("scan queue entry: %w", err)
		}
		entry, err := queue.QueueEntryFactory{}.Restore(id, ticketID, template, prefix, command, version)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate queue entries: %w", err)
	}
	return entries, nil
}

func applyQueueEntryChanges(ctx context.Context, execer stateExecer, current []queue.QueueEntry, next []queue.QueueEntry) error {
	currentByID := make(map[string]queue.QueueEntry, len(current))
	for _, entry := range current {
		currentByID[entry.ID] = entry
	}
	nextByID := make(map[string]struct{}, len(next))
	for _, entry := range next {
		if _, exists := nextByID[entry.ID]; exists {
			return fmt.Errorf("duplicate queue entry id %q", entry.ID)
		}
		nextByID[entry.ID] = struct{}{}
	}
	for _, entry := range current {
		if _, exists := nextByID[entry.ID]; exists {
			continue
		}
		result, err := execer.ExecContext(ctx, "DELETE FROM queue_entries WHERE id = ? AND version = ?", entry.ID, entry.Version)
		if err != nil {
			return fmt.Errorf("delete queue entry %q: %w", entry.ID, err)
		}
		if err := requireVersionedRow(result, "delete", "queue entry", entry.ID, entry.Version); err != nil {
			return err
		}
	}
	for _, entry := range next {
		stored, exists := currentByID[entry.ID]
		if exists && stored.Version != entry.Version {
			return fmt.Errorf("%w: queue entry %q expected version %d", domain.ErrVersionConflict, entry.ID, entry.Version)
		}
		if exists {
			if stored != entry {
				return fmt.Errorf("queue entry %q cannot change after it is enqueued", entry.ID)
			}
			continue
		}
		if entry.Version != 0 {
			return fmt.Errorf("%w: queue entry %q expected version %d but it is no longer stored", domain.ErrVersionConflict, entry.ID, entry.Version)
		}
		request := entry.Request
		if _, err := execer.ExecContext(ctx, "INSERT INTO queue_entries (id, ticket_id, template, prefix, command, version) VALUES (?, ?, ?, ?, ?, 1)",
			entry.ID, entry.TicketID, request.Template, request.Prefix, request.Command); err != nil {
			return fmt.Errorf("insert queue entry %q: %w", entry.ID, err)
		}
	}
	return nil
}
