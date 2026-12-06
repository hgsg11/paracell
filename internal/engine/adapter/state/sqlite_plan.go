package state

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"

	"github.com/hgsg11/paracell/internal/engine/domain/plan"
)

const (
	pathKindModify = "modify"
	pathKindCreate = "create"
	plansRowID     = 1
)

var planSchema = []string{
	`CREATE TABLE IF NOT EXISTS plans (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		version INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS plan_items (
		ticket_id TEXT PRIMARY KEY,
		sequence INTEGER NOT NULL UNIQUE
	)`,
	`CREATE TABLE IF NOT EXISTS plan_item_paths (
		ticket_id TEXT NOT NULL REFERENCES plan_items(ticket_id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		kind TEXT NOT NULL CHECK (kind IN ('modify', 'create')),
		path TEXT NOT NULL,
		PRIMARY KEY (ticket_id, position),
		UNIQUE (ticket_id, path)
	)`,
}

type storedPlans struct {
	Version uint64
	Items   []plan.RestoredPlan
}

func queryPlans(ctx context.Context, queryer stateQueryer) (storedPlans, error) {
	var stored storedPlans
	versionRows, err := queryer.QueryContext(ctx, "SELECT version FROM plans WHERE id = ?", plansRowID)
	if err != nil {
		return storedPlans{}, fmt.Errorf("query plans: %w", err)
	}
	if versionRows.Next() {
		if err := versionRows.Scan(&stored.Version); err != nil {
			versionRows.Close()
			return storedPlans{}, fmt.Errorf("scan plans: %w", err)
		}
	}
	if err := versionRows.Err(); err != nil {
		versionRows.Close()
		return storedPlans{}, fmt.Errorf("iterate plans: %w", err)
	}
	versionRows.Close()
	rows, err := queryer.QueryContext(ctx, "SELECT ticket_id, sequence FROM plan_items ORDER BY sequence")
	if err != nil {
		return storedPlans{}, fmt.Errorf("query plan items: %w", err)
	}
	index := map[string]int{}
	for rows.Next() {
		var item plan.RestoredPlan
		if err := rows.Scan(&item.TicketID, &item.Sequence); err != nil {
			rows.Close()
			return storedPlans{}, fmt.Errorf("scan plan item: %w", err)
		}
		index[item.TicketID] = len(stored.Items)
		stored.Items = append(stored.Items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return storedPlans{}, fmt.Errorf("iterate plan items: %w", err)
	}
	rows.Close()
	paths, err := queryer.QueryContext(ctx, "SELECT ticket_id, kind, path FROM plan_item_paths ORDER BY ticket_id, position")
	if err != nil {
		return storedPlans{}, fmt.Errorf("query plan paths: %w", err)
	}
	defer paths.Close()
	for paths.Next() {
		var ticketID, kind, path string
		if err := paths.Scan(&ticketID, &kind, &path); err != nil {
			return storedPlans{}, fmt.Errorf("scan plan path: %w", err)
		}
		i, ok := index[ticketID]
		if !ok {
			return storedPlans{}, fmt.Errorf("plan path %q refers to unknown plan of ticket %q", path, ticketID)
		}
		switch kind {
		case pathKindModify:
			stored.Items[i].Modify = append(stored.Items[i].Modify, path)
		case pathKindCreate:
			stored.Items[i].Create = append(stored.Items[i].Create, path)
		default:
			return storedPlans{}, fmt.Errorf("plan of ticket %q has unsupported path kind %q", ticketID, kind)
		}
	}
	if err := paths.Err(); err != nil {
		return storedPlans{}, fmt.Errorf("iterate plan paths: %w", err)
	}
	return stored, nil
}

func loadPlans(ctx context.Context, queryer stateQueryer) (plan.Plans, error) {
	stored, err := queryPlans(ctx, queryer)
	if err != nil {
		return plan.Plans{}, err
	}
	return plan.PlansFactory{}.Restore(stored.Items, stored.Version)
}

func applyPlansChanges(ctx context.Context, execer stateExecer, current plan.Plans, next plan.Plans) error {
	if reflect.DeepEqual(normalizedItems(current.Items), normalizedItems(next.Items)) {
		return nil
	}
	if err := advancePlansVersion(ctx, execer, next.Version); err != nil {
		return err
	}
	if _, err := execer.ExecContext(ctx, "DELETE FROM plan_items"); err != nil {
		return fmt.Errorf("delete plan items: %w", err)
	}
	for _, item := range next.Items {
		if err := insertPlanItem(ctx, execer, item); err != nil {
			return err
		}
	}
	return nil
}

func advancePlansVersion(ctx context.Context, execer stateExecer, version uint64) error {
	var result sql.Result
	var err error
	if version == 0 {
		result, err = execer.ExecContext(ctx, "INSERT INTO plans (id, version) SELECT ?, 1 WHERE NOT EXISTS (SELECT 1 FROM plans)", plansRowID)
	} else {
		result, err = execer.ExecContext(ctx, "UPDATE plans SET version = version + 1 WHERE id = ? AND version = ?", plansRowID, version)
	}
	if err != nil {
		return fmt.Errorf("write plans: %w", err)
	}
	return requireVersionedRow(result, "update", "plans", "project", version)
}

func insertPlanItem(ctx context.Context, execer stateExecer, item plan.Plan) error {
	if _, err := execer.ExecContext(ctx, "INSERT INTO plan_items (ticket_id, sequence) VALUES (?, ?)", item.TicketID, item.Sequence); err != nil {
		return fmt.Errorf("insert plan of ticket %q: %w", item.TicketID, err)
	}
	position := 0
	for _, group := range []struct {
		kind  string
		paths []plan.WorkspacePath
	}{{pathKindModify, item.Modify}, {pathKindCreate, item.Create}} {
		for _, path := range group.paths {
			if _, err := execer.ExecContext(ctx, "INSERT INTO plan_item_paths (ticket_id, position, kind, path) VALUES (?, ?, ?, ?)",
				item.TicketID, position, group.kind, path.Value); err != nil {
				return fmt.Errorf("insert plan of ticket %q path %q: %w", item.TicketID, path.Value, err)
			}
			position++
		}
	}
	return nil
}

func normalizedItems(items []plan.Plan) []plan.Plan {
	if len(items) == 0 {
		return nil
	}
	return items
}

func clonePlans(p plan.Plans) plan.Plans {
	cloned := plan.Plans{Version: p.Version}
	for _, item := range p.Items {
		item.Modify = append([]plan.WorkspacePath(nil), item.Modify...)
		item.Create = append([]plan.WorkspacePath(nil), item.Create...)
		cloned.Items = append(cloned.Items, item)
	}
	return cloned
}
