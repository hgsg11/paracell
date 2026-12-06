package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/usecase"
	_ "modernc.org/sqlite"
)

type SQLiteCellAdapter struct{ Path string }

func NewSQLiteCellAdapter(path string) SQLiteCellAdapter {
	return SQLiteCellAdapter{Path: path}
}

func (a SQLiteCellAdapter) Initialize(ctx context.Context) error {
	db, err := a.open(ctx)
	if err != nil {
		return err
	}
	return db.Close()
}

func (a SQLiteCellAdapter) LoadCells(ctx context.Context) (usecase.CellSet, error) {
	db, err := a.open(ctx)
	if err != nil {
		return usecase.CellSet{}, err
	}
	defer db.Close()
	return loadCells(ctx, db)
}

func (a SQLiteCellAdapter) UpdateCells(ctx context.Context, update func(usecase.CellSet) (usecase.CellSet, error)) error {
	db, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open state connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin state update: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	current, err := loadCells(ctx, conn)
	if err != nil {
		return err
	}
	next, err := update(cloneCellSet(current))
	if err != nil {
		return err
	}
	if err := validateCellSet(next); err != nil {
		return err
	}
	if err := applyCellChanges(ctx, conn, current, next); err != nil {
		return err
	}
	if err := applyTicketChanges(ctx, conn, current.Tickets, next.Tickets); err != nil {
		return err
	}
	if err := applyPlansChanges(ctx, conn, current.Plans, next.Plans); err != nil {
		return err
	}
	if err := applyQueueEntryChanges(ctx, conn, current.QueueEntries, next.QueueEntries); err != nil {
		return err
	}
	if err := applyReviewChanges(ctx, conn, current.Reviews, next.Reviews); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit state update: %w", err)
	}
	committed = true
	return nil
}

func (a SQLiteCellAdapter) SaveCells(ctx context.Context, groups []cell.CellGroup, commanders []cell.CommanderCell) error {
	return a.UpdateCells(ctx, func(latest usecase.CellSet) (usecase.CellSet, error) {
		next := usecase.NewCellSet(groups, commanders, nil, nil)
		next.Tickets, next.Plans, next.QueueEntries = latest.Tickets, latest.Plans, latest.QueueEntries
		return next, nil
	})
}

func (a SQLiteCellAdapter) open(ctx context.Context) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}
	db, err := sql.Open("sqlite", a.Path)
	if err != nil {
		return nil, fmt.Errorf("open state database: %w", err)
	}
	db.SetMaxOpenConns(1)
	for _, statement := range []string{"PRAGMA busy_timeout = 10000", "PRAGMA foreign_keys = ON"} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("configure state database: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil && !isSQLiteContention(err) {
		db.Close()
		return nil, fmt.Errorf("enable state WAL: %w", err)
	}
	for _, schema := range [][]string{cellSchema, ticketSchema, planSchema, queueSchema, reviewSchema} {
		for _, statement := range schema {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				db.Close()
				return nil, fmt.Errorf("initialize state schema: %w", err)
			}
		}
	}
	if err := migrateLegacyCells(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func isSQLiteContention(err error) bool {
	var sqliteErr interface{ Code() int }
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == 5 || code == 6
}

type stateQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadCells(ctx context.Context, queryer stateQueryer) (usecase.CellSet, error) {
	set := usecase.NewCellSet(nil, nil, nil, nil)
	groupRows, err := cellGroupTable.query(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	for _, row := range groupRows {
		group, err := restoreCellGroup(row)
		if err != nil {
			return usecase.CellSet{}, err
		}
		set.Groups = append(set.Groups, group)
	}
	commanderRows, err := commanderCellTable.query(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	for _, row := range commanderRows {
		commander, err := restoreCommanderCell(row)
		if err != nil {
			return usecase.CellSet{}, err
		}
		set.Commanders = append(set.Commanders, commander)
	}
	targetRows, err := targetCellTable.query(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	for _, row := range targetRows {
		target, err := restoreTargetCell(row)
		if err != nil {
			return usecase.CellSet{}, err
		}
		set.Targets = append(set.Targets, target)
	}
	dependencyRows, err := dependencyCellTable.query(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	for _, row := range dependencyRows {
		dependency, err := restoreDependencyCell(row)
		if err != nil {
			return usecase.CellSet{}, err
		}
		set.Dependencies = append(set.Dependencies, dependency)
	}
	tickets, err := loadTickets(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	set.Tickets = tickets
	plans, err := loadPlans(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	set.Plans = plans
	entries, err := loadQueueEntries(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	set.QueueEntries = entries
	reviews, err := loadReviews(ctx, queryer)
	if err != nil {
		return usecase.CellSet{}, err
	}
	set.Reviews = reviews
	if err := validateCellSet(set); err != nil {
		return usecase.CellSet{}, fmt.Errorf("validate persisted Cells: %w", err)
	}
	return set, nil
}

func validateCellSet(set usecase.CellSet) error {
	tickets := make(map[string]struct{}, len(set.Tickets))
	for _, t := range set.Tickets {
		if _, exists := tickets[t.ID]; exists {
			return fmt.Errorf("duplicate ticket id %q", t.ID)
		}
		tickets[t.ID] = struct{}{}
	}
	groups := make(map[string]bool, len(set.Groups))
	startedTickets := make(map[string]struct{}, len(set.Groups))
	for _, group := range set.Groups {
		if _, exists := groups[group.ID()]; exists {
			return fmt.Errorf("duplicate CellGroup id %q", group.ID())
		}
		groups[group.ID()] = false
		if group.TicketID() == "" {
			continue
		}
		if _, exists := tickets[group.TicketID()]; !exists {
			return fmt.Errorf("CellGroup %q has unknown ticket %q", group.ID(), group.TicketID())
		}
		if _, exists := startedTickets[group.TicketID()]; exists {
			return fmt.Errorf("ticket %q has more than one CellGroup", group.TicketID())
		}
		startedTickets[group.TicketID()] = struct{}{}
	}
	for _, item := range set.Plans.Items {
		if _, exists := tickets[item.TicketID]; !exists {
			return fmt.Errorf("plan has unknown ticket %q", item.TicketID)
		}
	}
	entries := make(map[string]struct{}, len(set.QueueEntries))
	for _, entry := range set.QueueEntries {
		if _, exists := tickets[entry.TicketID]; !exists {
			return fmt.Errorf("queue entry %q has unknown ticket %q", entry.ID, entry.TicketID)
		}
		if _, exists := entries[entry.TicketID]; exists {
			return fmt.Errorf("ticket %q has more than one queue entry", entry.TicketID)
		}
		entries[entry.TicketID] = struct{}{}
	}
	commanders := make(map[string]struct{}, len(set.Commanders))
	for _, commander := range set.Commanders {
		if _, exists := commanders[commander.ID()]; exists {
			return fmt.Errorf("duplicate CommanderCell id %q", commander.ID())
		}
		commanders[commander.ID()] = struct{}{}
		hasCommander, exists := groups[commander.CellGroupID()]
		if !exists {
			return fmt.Errorf("CommanderCell %q has unknown CellGroup %q", commander.ID(), commander.CellGroupID())
		}
		if hasCommander {
			return fmt.Errorf("CellGroup %q has more than one CommanderCell", commander.CellGroupID())
		}
		groups[commander.CellGroupID()] = true
	}
	for id, hasCommander := range groups {
		if !hasCommander {
			return fmt.Errorf("CellGroup %q has no CommanderCell", id)
		}
	}
	targets := make(map[string]struct{}, len(set.Targets))
	for _, target := range set.Targets {
		if _, exists := groups[target.CellGroupID()]; !exists {
			return fmt.Errorf("TargetCell %q has unknown CellGroup %q", target.ID(), target.CellGroupID())
		}
		if _, exists := targets[target.ID()]; exists {
			return fmt.Errorf("duplicate TargetCell id %q", target.ID())
		}
		targets[target.ID()] = struct{}{}
	}
	dependencies := make(map[string]struct{}, len(set.Dependencies))
	for _, dependency := range set.Dependencies {
		if _, exists := groups[dependency.CellGroupID()]; !exists {
			return fmt.Errorf("DependencyCell %q has unknown CellGroup %q", dependency.ID(), dependency.CellGroupID())
		}
		if _, exists := dependencies[dependency.ID()]; exists {
			return fmt.Errorf("duplicate DependencyCell id %q", dependency.ID())
		}
		dependencies[dependency.ID()] = struct{}{}
	}
	reviews := make(map[string]struct{}, len(set.Reviews))
	reviewedTickets := make(map[string]struct{}, len(set.Reviews))
	for _, review := range set.Reviews {
		if _, exists := tickets[review.TicketID]; !exists {
			return fmt.Errorf("review %q has unknown ticket %q", review.ID, review.TicketID)
		}
		if _, exists := reviews[review.ID]; exists {
			return fmt.Errorf("duplicate review id %q", review.ID)
		}
		if _, exists := reviewedTickets[review.TicketID]; exists {
			return fmt.Errorf("ticket %q has more than one review", review.TicketID)
		}
		reviews[review.ID], reviewedTickets[review.TicketID] = struct{}{}, struct{}{}
	}
	return nil
}

type stateExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type cellRows struct {
	groups       []tableRow
	commanders   []tableRow
	targets      []tableRow
	dependencies []tableRow
}

func newCellRows(set usecase.CellSet) (cellRows, error) {
	var rows cellRows
	for _, group := range set.Groups {
		rows.groups = append(rows.groups, cellGroupRow(group))
	}
	for _, commander := range set.Commanders {
		row, err := commanderCellRow(commander)
		if err != nil {
			return cellRows{}, err
		}
		rows.commanders = append(rows.commanders, row)
	}
	for _, target := range set.Targets {
		row, err := targetCellRow(target)
		if err != nil {
			return cellRows{}, err
		}
		rows.targets = append(rows.targets, row)
	}
	for _, dependency := range set.Dependencies {
		row, err := dependencyCellRow(dependency)
		if err != nil {
			return cellRows{}, err
		}
		rows.dependencies = append(rows.dependencies, row)
	}
	return rows, nil
}

func applyCellChanges(ctx context.Context, execer stateExecer, current usecase.CellSet, next usecase.CellSet) error {
	currentRows, err := newCellRows(current)
	if err != nil {
		return err
	}
	nextRows, err := newCellRows(next)
	if err != nil {
		return err
	}
	if err := dependencyCellTable.deleteRemoved(ctx, execer, currentRows.dependencies, nextRows.dependencies); err != nil {
		return err
	}
	if err := targetCellTable.deleteRemoved(ctx, execer, currentRows.targets, nextRows.targets); err != nil {
		return err
	}
	if err := commanderCellTable.deleteRemoved(ctx, execer, currentRows.commanders, nextRows.commanders); err != nil {
		return err
	}
	if err := cellGroupTable.deleteRemoved(ctx, execer, currentRows.groups, nextRows.groups); err != nil {
		return err
	}
	if err := cellGroupTable.write(ctx, execer, currentRows.groups, nextRows.groups); err != nil {
		return err
	}
	if err := commanderCellTable.write(ctx, execer, currentRows.commanders, nextRows.commanders); err != nil {
		return err
	}
	if err := targetCellTable.write(ctx, execer, currentRows.targets, nextRows.targets); err != nil {
		return err
	}
	return dependencyCellTable.write(ctx, execer, currentRows.dependencies, nextRows.dependencies)
}

func cloneCellSet(set usecase.CellSet) usecase.CellSet {
	cloned := usecase.NewCellSet(set.Groups, set.Commanders, set.Targets, set.Dependencies)
	cloned.Tickets = append([]ticket.DevelopmentTicket(nil), set.Tickets...)
	cloned.Plans = clonePlans(set.Plans)
	cloned.QueueEntries = append([]queue.QueueEntry(nil), set.QueueEntries...)
	cloned.Reviews = cloneReviews(set.Reviews)
	return cloned
}
