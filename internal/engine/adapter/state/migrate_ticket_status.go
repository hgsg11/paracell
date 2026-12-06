package state

import (
	"context"
	"database/sql"
	"fmt"
)

var finishedTicketCleanup = []string{
	"DELETE FROM plan_item_paths WHERE ticket_id IN (SELECT id FROM tickets WHERE status IN ('merged', 'excluded'))",
	"DELETE FROM plan_items WHERE ticket_id IN (SELECT id FROM tickets WHERE status IN ('merged', 'excluded'))",
	"DELETE FROM queue_entries WHERE ticket_id IN (SELECT id FROM tickets WHERE status IN ('merged', 'excluded'))",
	"DELETE FROM tickets WHERE status IN ('merged', 'excluded')",
	"ALTER TABLE tickets DROP COLUMN status",
}

var startedTicketQueueEntryRestore = `INSERT INTO queue_entries (id, ticket_id, template, prefix, command, version)
	SELECT lower(hex(randomblob(16))), t.id, MIN(g.template), '', '', 1
	FROM tickets t JOIN cell_groups g ON g.ticket_id = t.id
	WHERE t.id NOT IN (SELECT ticket_id FROM queue_entries)
	GROUP BY t.id`

var reviewTableCleanup = []string{
	"DROP TABLE IF EXISTS review_pull_requests",
	"DROP TABLE IF EXISTS reviews",
}

func migrateTicketStatus(ctx context.Context, db *sql.DB) error {
	pending, err := hasTicketStatusLeftovers(ctx, db)
	if err != nil || !pending {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open state connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin ticket status migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	hasStatus, err := hasTicketStatusColumn(ctx, conn)
	if err != nil {
		return err
	}
	if hasStatus {
		if err := releaseFinishedTicketPlans(ctx, conn); err != nil {
			return err
		}
		for _, statement := range finishedTicketCleanup {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("remove finished tickets: %w", err)
			}
		}
		if _, err := conn.ExecContext(ctx, startedTicketQueueEntryRestore); err != nil {
			return fmt.Errorf("restore queue entries of started tickets: %w", err)
		}
	}
	for _, statement := range reviewTableCleanup {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("drop review tables: %w", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit ticket status migration: %w", err)
	}
	committed = true
	return nil
}

func hasTicketStatusLeftovers(ctx context.Context, queryer stateQueryer) (bool, error) {
	hasStatus, err := hasTicketStatusColumn(ctx, queryer)
	if err != nil || hasStatus {
		return hasStatus, err
	}
	return hasRows(ctx, queryer, "inspect review tables", "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('reviews', 'review_pull_requests')")
}

func hasTicketStatusColumn(ctx context.Context, queryer stateQueryer) (bool, error) {
	return hasRows(ctx, queryer, "inspect tickets table", "SELECT name FROM pragma_table_info('tickets') WHERE name = 'status'")
}

func releaseFinishedTicketPlans(ctx context.Context, execer stateExecer) error {
	if _, err := execer.ExecContext(ctx, `UPDATE plans SET version = version + 1
		WHERE EXISTS (SELECT 1 FROM plan_items WHERE ticket_id IN (SELECT id FROM tickets WHERE status IN ('merged', 'excluded')))`); err != nil {
		return fmt.Errorf("advance plans version: %w", err)
	}
	return nil
}

func hasRows(ctx context.Context, queryer stateQueryer, operation string, statement string) (bool, error) {
	rows, err := queryer.QueryContext(ctx, statement)
	if err != nil {
		return false, fmt.Errorf("%s: %w", operation, err)
	}
	defer rows.Close()
	found := rows.Next()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("%s: %w", operation, err)
	}
	return found, nil
}
