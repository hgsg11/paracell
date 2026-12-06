package state

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

var cellSchema = []string{
	`CREATE TABLE IF NOT EXISTS cell_groups (
		id TEXT PRIMARY KEY,
		ticket_id TEXT NOT NULL,
		issue TEXT NOT NULL UNIQUE,
		project TEXT NOT NULL,
		template TEXT NOT NULL,
		source_driver TEXT NOT NULL,
		container_driver TEXT NOT NULL,
		notification_driver TEXT NOT NULL,
		creation_status TEXT NOT NULL,
		failed_stage TEXT NOT NULL,
		last_error TEXT NOT NULL,
		version INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS commander_cells (
		id TEXT PRIMARY KEY,
		cell_group_id TEXT NOT NULL UNIQUE REFERENCES cell_groups(id),
		workspace_driver TEXT NOT NULL,
		windows TEXT NOT NULL,
		status TEXT NOT NULL,
		version INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS target_cells (
		id TEXT PRIMARY KEY,
		cell_group_id TEXT NOT NULL REFERENCES cell_groups(id),
		name TEXT NOT NULL,
		source TEXT NOT NULL,
		containers TEXT NOT NULL,
		version INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS dependency_cells (
		id TEXT PRIMARY KEY,
		cell_group_id TEXT NOT NULL REFERENCES cell_groups(id),
		name TEXT NOT NULL,
		source_container TEXT NOT NULL,
		network TEXT NOT NULL,
		version INTEGER NOT NULL
	)`,
}

type cellTable struct {
	name      string
	aggregate string
	columns   []string
}

var (
	cellGroupTable = cellTable{
		name: "cell_groups", aggregate: "CellGroup",
		columns: []string{"ticket_id", "issue", "project", "template", "source_driver", "container_driver", "notification_driver", "creation_status", "failed_stage", "last_error"},
	}
	commanderCellTable = cellTable{
		name: "commander_cells", aggregate: "CommanderCell",
		columns: []string{"cell_group_id", "workspace_driver", "windows", "status"},
	}
	targetCellTable = cellTable{
		name: "target_cells", aggregate: "TargetCell",
		columns: []string{"cell_group_id", "name", "source", "containers"},
	}
	dependencyCellTable = cellTable{
		name: "dependency_cells", aggregate: "DependencyCell",
		columns: []string{"cell_group_id", "name", "source_container", "network"},
	}
)

type tableRow struct {
	id      string
	version uint64
	values  []string
}

type windowRecord struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

type sourceRecord struct {
	Path   string `json:"path"`
	Base   string `json:"base"`
	Branch string `json:"branch"`
}

type containerRecord struct {
	Network         []string `json:"network"`
	SourceContainer string   `json:"sourceContainer"`
}

func (t cellTable) query(ctx context.Context, queryer stateQueryer) ([]tableRow, error) {
	statement := "SELECT id, version"
	for _, column := range t.columns {
		statement += ", " + column
	}
	statement += " FROM " + t.name + " ORDER BY rowid"
	rows, err := queryer.QueryContext(ctx, statement)
	if err != nil {
		return nil, fmt.Errorf("query %s: %w", t.name, err)
	}
	defer rows.Close()
	var stored []tableRow
	for rows.Next() {
		row := tableRow{values: make([]string, len(t.columns))}
		targets := []any{&row.id, &row.version}
		for i := range row.values {
			targets = append(targets, &row.values[i])
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("scan %s: %w", t.aggregate, err)
		}
		stored = append(stored, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s: %w", t.name, err)
	}
	return stored, nil
}

func (t cellTable) deleteRemoved(ctx context.Context, execer stateExecer, current []tableRow, next []tableRow) error {
	kept := make(map[string]struct{}, len(next))
	for _, row := range next {
		kept[row.id] = struct{}{}
	}
	for _, row := range current {
		if _, exists := kept[row.id]; exists {
			continue
		}
		result, err := execer.ExecContext(ctx, "DELETE FROM "+t.name+" WHERE id = ? AND version = ?", row.id, row.version)
		if err != nil {
			return fmt.Errorf("delete %s %q: %w", t.aggregate, row.id, err)
		}
		if err := requireVersionedRow(result, "delete", t.aggregate, row.id, row.version); err != nil {
			return err
		}
	}
	return nil
}

func (t cellTable) write(ctx context.Context, execer stateExecer, current []tableRow, next []tableRow) error {
	stored := make(map[string]tableRow, len(current))
	for _, row := range current {
		stored[row.id] = row
	}
	for _, row := range next {
		existing, exists := stored[row.id]
		if !exists {
			if err := t.insert(ctx, execer, row); err != nil {
				return err
			}
			continue
		}
		if reflect.DeepEqual(existing.values, row.values) {
			continue
		}
		if err := t.update(ctx, execer, row); err != nil {
			return err
		}
	}
	return nil
}

func (t cellTable) insert(ctx context.Context, execer stateExecer, row tableRow) error {
	if row.version != 0 {
		return fmt.Errorf("new %s %q must not have a version, found %d", t.aggregate, row.id, row.version)
	}
	statement := "INSERT INTO " + t.name + " (id, version"
	placeholders := "?, 1"
	args := []any{row.id}
	for i, column := range t.columns {
		statement += ", " + column
		placeholders += ", ?"
		args = append(args, row.values[i])
	}
	if _, err := execer.ExecContext(ctx, statement+") VALUES ("+placeholders+")", args...); err != nil {
		return fmt.Errorf("insert %s %q: %w", t.aggregate, row.id, err)
	}
	return nil
}

func (t cellTable) update(ctx context.Context, execer stateExecer, row tableRow) error {
	statement := "UPDATE " + t.name + " SET "
	args := make([]any, 0, len(t.columns)+2)
	for i, column := range t.columns {
		statement += column + " = ?, "
		args = append(args, row.values[i])
	}
	statement += "version = version + 1 WHERE id = ? AND version = ?"
	args = append(args, row.id, row.version)
	result, err := execer.ExecContext(ctx, statement, args...)
	if err != nil {
		return fmt.Errorf("update %s %q: %w", t.aggregate, row.id, err)
	}
	return requireVersionedRow(result, "update", t.aggregate, row.id, row.version)
}

func encodeColumn(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func cellGroupRow(group cell.CellGroup) tableRow {
	creation := group.Creation()
	return tableRow{id: group.ID(), version: group.Version(), values: []string{
		group.TicketID(), group.Issue(), group.Project(), group.Template(),
		group.SourceDriver(), group.ContainerDriver(), group.NotificationDriver(),
		string(creation.Status()), string(creation.FailedStage()), creation.LastError(),
	}}
}

func commanderCellRow(commander cell.CommanderCell) (tableRow, error) {
	workspace := commander.Workspace()
	windows := make([]windowRecord, 0, len(workspace.Windows()))
	for _, window := range workspace.Windows() {
		windows = append(windows, windowRecord{Name: window.Name(), Command: window.Command()})
	}
	encoded, err := encodeColumn(windows)
	if err != nil {
		return tableRow{}, fmt.Errorf("encode CommanderCell %q windows: %w", commander.ID(), err)
	}
	return tableRow{id: commander.ID(), version: commander.Version(), values: []string{
		commander.CellGroupID(), workspace.Driver(), encoded, string(commander.Status()),
	}}, nil
}

func targetCellRow(target cell.TargetCell) (tableRow, error) {
	var source *sourceRecord
	if value, ok := target.Source(); ok {
		source = &sourceRecord{Path: value.Path(), Base: value.Base(), Branch: value.Branch()}
	}
	containers := make([]containerRecord, 0, len(target.Containers()))
	for _, container := range target.Containers() {
		containers = append(containers, containerRecord{Network: container.Network(), SourceContainer: container.SourceContainer()})
	}
	encodedSource, err := encodeColumn(source)
	if err != nil {
		return tableRow{}, fmt.Errorf("encode TargetCell %q source: %w", target.ID(), err)
	}
	encodedContainers, err := encodeColumn(containers)
	if err != nil {
		return tableRow{}, fmt.Errorf("encode TargetCell %q containers: %w", target.ID(), err)
	}
	return tableRow{id: target.ID(), version: target.Version(), values: []string{
		target.CellGroupID(), target.Name(), encodedSource, encodedContainers,
	}}, nil
}

func dependencyCellRow(dependency cell.DependencyCell) (tableRow, error) {
	container := dependency.Container()
	network, err := encodeColumn(container.Network())
	if err != nil {
		return tableRow{}, fmt.Errorf("encode DependencyCell %q network: %w", dependency.ID(), err)
	}
	return tableRow{id: dependency.ID(), version: dependency.Version(), values: []string{
		dependency.CellGroupID(), dependency.Name(), container.SourceContainer(), network,
	}}, nil
}

func restoreCellGroup(row tableRow) (cell.CellGroup, error) {
	v := row.values
	group, err := cell.CellGroupFactory{}.Restore(row.id, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9], row.version)
	if err != nil {
		return cell.CellGroup{}, fmt.Errorf("restore CellGroup %q: %w", row.id, err)
	}
	return group, nil
}

func restoreCommanderCell(row tableRow) (cell.CommanderCell, error) {
	var records []windowRecord
	if err := json.Unmarshal([]byte(row.values[2]), &records); err != nil {
		return cell.CommanderCell{}, fmt.Errorf("decode CommanderCell %q windows: %w", row.id, err)
	}
	windows := make([]cell.WorkspaceWindow, 0, len(records))
	for _, record := range records {
		window, err := cell.NewWorkspaceWindow(record.Name, record.Command)
		if err != nil {
			return cell.CommanderCell{}, fmt.Errorf("restore CommanderCell %q: %w", row.id, err)
		}
		windows = append(windows, window)
	}
	workspace, err := cell.NewWorkspace(row.values[1], windows)
	if err != nil {
		return cell.CommanderCell{}, fmt.Errorf("restore CommanderCell %q: %w", row.id, err)
	}
	commander, err := cell.CommanderCellFactory{}.Restore(row.id, row.values[0], workspace, row.values[3], row.version)
	if err != nil {
		return cell.CommanderCell{}, fmt.Errorf("restore CommanderCell %q: %w", row.id, err)
	}
	return commander, nil
}

func restoreTargetCell(row tableRow) (cell.TargetCell, error) {
	var sourceValue *sourceRecord
	if err := json.Unmarshal([]byte(row.values[2]), &sourceValue); err != nil {
		return cell.TargetCell{}, fmt.Errorf("decode TargetCell %q source: %w", row.id, err)
	}
	var records []containerRecord
	if err := json.Unmarshal([]byte(row.values[3]), &records); err != nil {
		return cell.TargetCell{}, fmt.Errorf("decode TargetCell %q containers: %w", row.id, err)
	}
	var source *cell.Source
	if sourceValue != nil {
		value, err := cell.NewSource(sourceValue.Path, sourceValue.Base, sourceValue.Branch)
		if err != nil {
			return cell.TargetCell{}, fmt.Errorf("restore TargetCell %q: %w", row.id, err)
		}
		source = &value
	}
	containers := make([]cell.Container, 0, len(records))
	for _, record := range records {
		container, err := cell.NewContainer(record.Network, record.SourceContainer)
		if err != nil {
			return cell.TargetCell{}, fmt.Errorf("restore TargetCell %q: %w", row.id, err)
		}
		containers = append(containers, container)
	}
	target, err := cell.TargetCellFactory{}.Restore(row.id, row.values[0], row.values[1], source, containers, row.version)
	if err != nil {
		return cell.TargetCell{}, fmt.Errorf("restore TargetCell %q: %w", row.id, err)
	}
	return target, nil
}

func restoreDependencyCell(row tableRow) (cell.DependencyCell, error) {
	var network []string
	if err := json.Unmarshal([]byte(row.values[3]), &network); err != nil {
		return cell.DependencyCell{}, fmt.Errorf("decode DependencyCell %q network: %w", row.id, err)
	}
	container, err := cell.NewContainer(network, row.values[2])
	if err != nil {
		return cell.DependencyCell{}, fmt.Errorf("restore DependencyCell %q: %w", row.id, err)
	}
	dependency, err := cell.DependencyCellFactory{}.Restore(row.id, row.values[0], row.values[1], container, row.version)
	if err != nil {
		return cell.DependencyCell{}, fmt.Errorf("restore DependencyCell %q: %w", row.id, err)
	}
	return dependency, nil
}
