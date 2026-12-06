package state

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/template"
)

type legacyCellRow struct {
	ID      string
	Version uint64
	Record  legacyCellRecord
}

func migrateLegacyCells(ctx context.Context, db *sql.DB) error {
	exists, err := hasLegacyCellsTable(ctx, db)
	if err != nil || !exists {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open state connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin legacy cells migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	exists, err = hasLegacyCellsTable(ctx, conn)
	if err != nil {
		return err
	}
	if exists {
		rows, err := queryLegacyCellRows(ctx, conn)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := insertLegacyCellRow(ctx, conn, row); err != nil {
				return fmt.Errorf("migrate CommanderCell %q: %w", row.ID, err)
			}
		}
		if _, err := conn.ExecContext(ctx, "DROP TABLE cells"); err != nil {
			return fmt.Errorf("drop legacy cells table: %w", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit legacy cells migration: %w", err)
	}
	committed = true
	return nil
}

func hasLegacyCellsTable(ctx context.Context, queryer stateQueryer) (bool, error) {
	rows, err := queryer.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'cells'")
	if err != nil {
		return false, fmt.Errorf("inspect legacy cells table: %w", err)
	}
	defer rows.Close()
	exists := rows.Next()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("inspect legacy cells table: %w", err)
	}
	return exists, nil
}

func queryLegacyCellRows(ctx context.Context, queryer stateQueryer) ([]legacyCellRow, error) {
	rows, err := queryer.QueryContext(ctx, "SELECT id, version, record FROM cells ORDER BY position")
	if err != nil {
		return nil, fmt.Errorf("query legacy cells: %w", err)
	}
	defer rows.Close()
	var stored []legacyCellRow
	for rows.Next() {
		var id string
		var version uint64
		var data []byte
		if err := rows.Scan(&id, &version, &data); err != nil {
			return nil, fmt.Errorf("scan legacy CommanderCell: %w", err)
		}
		record, err := decodeLegacyCellRecord(data, version)
		if err != nil {
			return nil, fmt.Errorf("decode CommanderCell %q: %w", id, err)
		}
		if record.Commander.ID != id {
			return nil, fmt.Errorf("CommanderCell %q identity does not match its state row", id)
		}
		stored = append(stored, legacyCellRow{ID: id, Version: version, Record: record})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate legacy CommanderCells: %w", err)
	}
	return stored, nil
}

func insertLegacyCellRow(ctx context.Context, execer stateExecer, row legacyCellRow) error {
	group := row.Record.CellGroup
	notificationDriver := group.NotificationDriver
	if notificationDriver == "" {
		defaultDriver, err := template.NewNotificationDriverType(notificationDriver)
		if err != nil {
			return fmt.Errorf("CellGroup %q notification driver: %w", group.ID, err)
		}
		notificationDriver = string(defaultDriver)
	}
	if _, err := execer.ExecContext(ctx, `INSERT INTO cell_groups (id, ticket_id, issue, project, template, source_driver, container_driver, notification_driver, creation_status, failed_stage, last_error, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
		group.ID, group.TicketID, group.Issue, group.Project, group.Template, group.SourceDriver, group.ContainerDriver, notificationDriver,
		group.Creation.Status, group.Creation.FailedStage, group.Creation.LastError); err != nil {
		return fmt.Errorf("insert CellGroup %q: %w", group.ID, err)
	}
	commander := row.Record.Commander
	windows, err := encodeColumn(append([]windowRecord{}, commander.Workspace.Windows...))
	if err != nil {
		return fmt.Errorf("encode CommanderCell %q windows: %w", commander.ID, err)
	}
	if _, err := execer.ExecContext(ctx, "INSERT INTO commander_cells (id, cell_group_id, workspace_driver, windows, status, version) VALUES (?, ?, ?, ?, ?, 1)",
		commander.ID, commander.CellGroupID, commander.Workspace.Driver, windows, commander.Status); err != nil {
		return fmt.Errorf("insert CommanderCell %q: %w", commander.ID, err)
	}
	for _, target := range row.Record.Targets {
		source, err := encodeColumn(target.Source)
		if err != nil {
			return fmt.Errorf("encode TargetCell %q source: %w", target.ID, err)
		}
		containers := make([]containerRecord, 0, len(target.Containers))
		for _, container := range target.Containers {
			containers = append(containers, containerRecord{Network: container.Network, SourceContainer: container.SourceContainer})
		}
		encodedContainers, err := encodeColumn(containers)
		if err != nil {
			return fmt.Errorf("encode TargetCell %q containers: %w", target.ID, err)
		}
		if _, err := execer.ExecContext(ctx, "INSERT INTO target_cells (id, cell_group_id, name, source, containers, version) VALUES (?, ?, ?, ?, ?, 1)",
			target.ID, target.CellGroupID, target.Name, source, encodedContainers); err != nil {
			return fmt.Errorf("insert TargetCell %q: %w", target.ID, err)
		}
	}
	for _, dependency := range row.Record.Dependencies {
		network, err := encodeColumn(dependency.Container.Network)
		if err != nil {
			return fmt.Errorf("encode DependencyCell %q network: %w", dependency.ID, err)
		}
		if _, err := execer.ExecContext(ctx, "INSERT INTO dependency_cells (id, cell_group_id, name, source_container, network, version) VALUES (?, ?, ?, ?, ?, 1)",
			dependency.ID, dependency.CellGroupID, dependency.Name, dependency.Container.SourceContainer, network); err != nil {
			return fmt.Errorf("insert DependencyCell %q: %w", dependency.ID, err)
		}
	}
	return nil
}
