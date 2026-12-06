package state

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

func releaseTwoCellRecord(groupID, commanderID, ticketID, issue string) string {
	return fmt.Sprintf(`{
 "cellGroup": {"id":%q,"ticketId":%q,"issue":%q,"project":"sample","template":"feat","notificationDriver":"none","sourceDriver":"git","containerDriver":"none","creation":{"status":"ready","failedStage":"","lastError":""}},
 "commander": {"id":%q,"cellGroupId":%q,"workspace":{"driver":"tmux","windows":[]},"status":"ready"},
 "targets": [],
 "dependencies": []
}`, groupID, ticketID, issue, commanderID, groupID)
}

func newReleaseTwoStateAdapter(t *testing.T) SQLiteCellAdapter {
	t.Helper()
	adapter := newTestAdapter(t)
	db, err := sql.Open("sqlite", adapter.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	statements := []string{
		`CREATE TABLE cells (id TEXT PRIMARY KEY, issue TEXT NOT NULL UNIQUE, position INTEGER NOT NULL UNIQUE, version INTEGER NOT NULL, record BLOB NOT NULL)`,
		`CREATE TABLE tickets (id TEXT PRIMARY KEY, issue TEXT NOT NULL, title TEXT NOT NULL, status TEXT NOT NULL, version INTEGER NOT NULL)`,
		`CREATE TABLE plans (id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL)`,
		`CREATE TABLE plan_items (ticket_id TEXT PRIMARY KEY, sequence INTEGER NOT NULL UNIQUE)`,
		`CREATE TABLE plan_item_paths (ticket_id TEXT NOT NULL REFERENCES plan_items(ticket_id) ON DELETE CASCADE, position INTEGER NOT NULL, kind TEXT NOT NULL CHECK (kind IN ('modify', 'create')), path TEXT NOT NULL, PRIMARY KEY (ticket_id, position), UNIQUE (ticket_id, path))`,
		`CREATE TABLE queue_entries (id TEXT PRIMARY KEY, ticket_id TEXT NOT NULL UNIQUE, template TEXT NOT NULL, prefix TEXT NOT NULL, command TEXT NOT NULL, version INTEGER NOT NULL)`,
		`CREATE TABLE reviews (id TEXT PRIMARY KEY, ticket_id TEXT NOT NULL UNIQUE, handled_until TEXT NOT NULL, version INTEGER NOT NULL)`,
		`CREATE TABLE review_pull_requests (review_id TEXT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE, position INTEGER NOT NULL, target_cell_id TEXT NOT NULL, number TEXT NOT NULL, PRIMARY KEY (review_id, position), UNIQUE (review_id, target_cell_id))`,
		`INSERT INTO tickets VALUES ('t-merged', '11', 'merged title', 'merged', 4), ('t-impl', '10', 'implementing title', 'implementing', 2), ('t-wait', '12', 'waiting title', 'waiting', 1), ('t-excluded', '13', 'excluded title', 'excluded', 3), ('t-review', '14', 'review title', 'in_review', 3)`,
		`INSERT INTO plans VALUES (1, 5)`,
		`INSERT INTO plan_items VALUES ('t-merged', 1), ('t-impl', 2), ('t-wait', 3), ('t-excluded', 4), ('t-review', 5)`,
		`INSERT INTO plan_item_paths VALUES ('t-merged', 0, 'create', 'new.go'), ('t-impl', 0, 'modify', 'a.go'), ('t-wait', 0, 'modify', 'new.go'), ('t-excluded', 0, 'modify', 'b.go'), ('t-review', 0, 'modify', 'c.go')`,
		`INSERT INTO queue_entries VALUES ('e-wait', 't-wait', 'feat', '', '', 1), ('e-excluded', 't-excluded', 'feat', '', '', 1)`,
		`INSERT INTO reviews VALUES ('r1', 't-review', '0001-01-01T00:00:00Z', 1)`,
		`INSERT INTO review_pull_requests VALUES ('r1', 0, 'target-1', '180')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	for i, row := range [][4]string{{"g-impl", "c-impl", "t-impl", "10"}, {"g-merged", "c-merged", "t-merged", "11"}, {"g-review", "c-review", "t-review", "14"}} {
		if _, err := db.Exec("INSERT INTO cells VALUES (?, ?, ?, 1, ?)", row[1], row[3], i, []byte(releaseTwoCellRecord(row[0], row[1], row[2], row[3]))); err != nil {
			t.Fatal(err)
		}
	}
	return adapter
}

func hasTicketStatus(t *testing.T, adapter SQLiteCellAdapter) bool {
	t.Helper()
	db, err := sql.Open("sqlite", adapter.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	found, err := hasTicketStatusColumn(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestSQLiteState_AC5_2_0_0のstateから終わったチケットを消してPlanを解放し開始済みのチケットにQueueEntryを戻してstatus列とReviewのテーブルを外す(t *testing.T) {
	ctx := context.Background()
	adapter := newReleaseTwoStateAdapter(t)

	set, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	var tickets []string
	for _, stored := range set.Tickets {
		tickets = append(tickets, fmt.Sprintf("%s:%s:%d", stored.ID, stored.Title, stored.Version))
	}
	if fmt.Sprint(tickets) != "[t-impl:implementing title:2 t-wait:waiting title:1 t-review:review title:3]" {
		t.Fatalf("tickets = %v", tickets)
	}
	var planned []string
	for _, item := range set.Plans.Items {
		planned = append(planned, item.TicketID)
	}
	if fmt.Sprint(planned) != "[t-impl t-wait t-review]" || set.Plans.Version != 6 {
		t.Fatalf("plans = %v, version = %d", planned, set.Plans.Version)
	}
	if !set.Plans.IsStartable("t-wait") {
		t.Fatal("the waiting ticket still waits for the released plan of the merged ticket")
	}
	var queued []string
	for _, entry := range set.QueueEntries {
		queued = append(queued, fmt.Sprintf("%s:%s", entry.TicketID, entry.Request.Template))
	}
	if fmt.Sprint(queued) != "[t-wait:feat t-impl:feat t-review:feat]" {
		t.Fatalf("queue entries = %#v", set.QueueEntries)
	}
	if len(set.Groups) != 3 || set.Groups[1].TicketID() != "t-merged" {
		t.Fatalf("groups = %#v", set.Groups)
	}
	if hasTicketStatus(t, adapter) || hasTable(t, adapter, "reviews") || hasTable(t, adapter, "review_pull_requests") || hasTable(t, adapter, "cells") {
		t.Fatal("the 2.0.0 status column or review tables were kept")
	}
}

func TestSQLiteState_AC5_移行済みのstateを開き直しても何も変えない(t *testing.T) {
	ctx := context.Background()
	adapter := newReleaseTwoStateAdapter(t)
	first, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}

	second, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if len(second.Tickets) != len(first.Tickets) || second.Plans.Version != first.Plans.Version || len(second.Plans.Items) != len(first.Plans.Items) {
		t.Fatalf("first = %#v, second = %#v", first, second)
	}
}

func TestSQLiteState_AC5_移行したstateに新しいチケットを書ける(t *testing.T) {
	ctx := context.Background()
	adapter := newReleaseTwoStateAdapter(t)

	enqueueState(t, adapter, "t-new", "20", []string{"d.go"}, nil)

	set, err := adapter.LoadCells(ctx)
	if err != nil || len(set.Tickets) != 4 || set.Tickets[3].ID != "t-new" || set.Tickets[3].Version != 1 {
		t.Fatalf("tickets = %#v, %v", set.Tickets, err)
	}
}
