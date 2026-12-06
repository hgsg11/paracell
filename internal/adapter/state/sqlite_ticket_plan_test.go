package state

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/query"
	"github.com/hgsg11/paracell/internal/usecase"
)

func newTestTicket(t *testing.T, id string, issue string, status ticket.TicketStatus) ticket.DevelopmentTicket {
	t.Helper()
	created, err := ticket.NewDevelopmentTicket(id, issue, "title of "+issue)
	if err != nil {
		t.Fatal(err)
	}
	created.Status = status
	return created
}

func planTestPaths(t *testing.T, values ...string) []plan.WorkspacePath {
	t.Helper()
	var paths []plan.WorkspacePath
	for _, value := range values {
		path, err := plan.NewWorkspacePath(value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func enqueueState(t *testing.T, adapter SQLiteCellAdapter, ticketID, issue string, modify []string, create []string) {
	t.Helper()
	waiting := newTestTicket(t, ticketID, issue, ticket.Waiting)
	item, err := plan.NewPlan(ticketID, modify, create)
	if err != nil {
		t.Fatal(err)
	}
	request, err := queue.NewForkRequest("feat", "fix", "run")
	if err != nil {
		t.Fatal(err)
	}
	entry, err := queue.NewQueueEntry("entry-"+issue, ticketID, request)
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		if _, err := set.Plans.Add(item, plan.NewExistingPaths(planTestPaths(t, modify...))); err != nil {
			return set, err
		}
		set.Tickets = append(set.Tickets, waiting)
		set.QueueEntries = append(set.QueueEntries, entry)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func startState(t *testing.T, adapter SQLiteCellAdapter, ticketID string, issue string) {
	t.Helper()
	group, commander := persistedTicketCell(t, "group-"+issue, "commander-"+issue, issue, ticketID)
	if err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		for i := range set.Tickets {
			if set.Tickets[i].ID == ticketID {
				if err := set.Tickets[i].Implementing(); err != nil {
					return set, err
				}
			}
		}
		set.QueueEntries = queue.WithoutTicketEntry(set.QueueEntries, ticketID)
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteStateはチケットとPlansとQueueEntryを保存し同じ値と版で戻す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)

	enqueueState(t, adapter, "t1", "1", []string{"b.go", "a.go"}, []string{"c.go"})
	enqueueState(t, adapter, "t2", "2", []string{"a.go"}, nil)
	got, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tickets) != 2 || got.Tickets[0] != (ticket.DevelopmentTicket{ID: "t1", Issue: "1", Title: "title of 1", Status: ticket.Waiting, Version: 1}) {
		t.Fatalf("tickets = %#v", got.Tickets)
	}
	wantPlan, _ := plan.NewPlan("t1", []string{"b.go", "a.go"}, []string{"c.go"})
	wantPlan.Sequence = 1
	if got.Plans.Version != 2 || len(got.Plans.Items) != 2 || !reflect.DeepEqual(got.Plans.Items[0], wantPlan) || got.Plans.Items[1].Sequence != 2 {
		t.Fatalf("plans = %#v", got.Plans)
	}
	if len(got.QueueEntries) != 2 || got.QueueEntries[0] != (queue.QueueEntry{ID: "entry-1", TicketID: "t1", Request: queue.ForkRequest{Template: "feat", Prefix: "fix", Command: "run"}, Version: 1}) {
		t.Fatalf("queue entries = %#v", got.QueueEntries)
	}
}

func TestSQLiteStateは開始でCellGroupにTicketIDを書きチケットを進めQueueEntryを消す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)

	startState(t, adapter, "t1", "1")
	got, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got.Groups[0].TicketID() != "t1" || got.Tickets[0].Status != ticket.Implementing || got.Tickets[0].Version != 2 || len(got.QueueEntries) != 0 || got.Plans.Version != 1 {
		t.Fatalf("got = %#v", got)
	}
	if got := storedTicketID(t, adapter, "group-1"); got != "t1" {
		t.Fatalf("ticket_id = %q", got)
	}
}

func storedTicketID(t *testing.T, adapter SQLiteCellAdapter, groupID string) string {
	t.Helper()
	db, err := adapter.open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var ticketID string
	if err := db.QueryRowContext(context.Background(), "SELECT ticket_id FROM cell_groups WHERE id = ?", groupID).Scan(&ticketID); err != nil {
		t.Fatal(err)
	}
	return ticketID
}

func TestSQLiteStateはfork由来のCellGroupにticketIdを書かない(t *testing.T) {
	adapter := newTestAdapter(t)
	group, commander := persistedTestCell(t, "group-1", "commander-1", "1")

	if err := adapter.SaveCells(context.Background(), []cell.CellGroup{group}, []cell.CommanderCell{commander}); err != nil {
		t.Fatal(err)
	}

	if got := storedTicketID(t, adapter, "group-1"); got != "" {
		t.Fatalf("ticket_id = %q", got)
	}
}

func TestSQLiteState_AC9_古い版のチケットの書き込みはErrVersionConflictになりDBを変えない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)
	enqueueState(t, adapter, "t2", "2", nil, []string{"b.go"})
	stale, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	startState(t, adapter, "t1", "1")

	err = adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Tickets[1].Title = "renamed"
		set.Tickets[0] = stale.Tickets[0]
		return set, set.Tickets[0].Excluded()
	})

	if !errors.Is(err, domain.ErrVersionConflict) || !strings.Contains(err.Error(), "version conflict") {
		t.Fatalf("error = %v", err)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil || got.Tickets[0].Status != ticket.Implementing || got.Tickets[0].Version != 2 || got.Tickets[1].Title != "title of 2" {
		t.Fatalf("state changed after conflict: %#v, %v", got.Tickets, err)
	}
}

func TestSQLiteState_AC9_古い版のPlansの書き込みはErrVersionConflictになりDBを変えない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)
	stale, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	enqueueState(t, adapter, "t2", "2", []string{"a.go"}, nil)

	err = adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Plans = stale.Plans
		set.Plans.Release("t1")
		return set, nil
	})

	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("error = %v", err)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil || got.Plans.Version != 2 || len(got.Plans.Items) != 2 {
		t.Fatalf("state changed after conflict: %#v, %v", got.Plans, err)
	}
}

func TestSQLiteState_AC9_古い版のQueueEntryの書き込みはErrVersionConflictになりDBを変えない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)
	enqueueState(t, adapter, "t2", "2", nil, []string{"b.go"})
	stale, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.QueueEntries = queue.WithoutTicketEntry(set.QueueEntries, "t2")
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	removedErr := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.QueueEntries = stale.QueueEntries
		return set, nil
	})
	changedErr := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.QueueEntries[0].Version = 7
		return set, nil
	})

	if !errors.Is(removedErr, domain.ErrVersionConflict) {
		t.Fatalf("entry removed by another writer: error = %v", removedErr)
	}
	if !errors.Is(changedErr, domain.ErrVersionConflict) {
		t.Fatalf("entry with another version: error = %v", changedErr)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil || len(got.QueueEntries) != 1 || got.QueueEntries[0].TicketID != "t1" || got.QueueEntries[0].Version != 1 {
		t.Fatalf("queue entries changed after conflict: %#v, %v", got.QueueEntries, err)
	}
}

func TestSQLiteState_AC9_古い版のReviewの書き込みはErrVersionConflictになりDBを変えない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)
	startState(t, adapter, "t1", "1")
	rev, err := review.NewReview("review-1", "t1", []review.PullRequestRef{{TargetCellID: "t", Number: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Reviews = append(set.Reviews, rev)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	stale, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	handled := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		return set, set.Reviews[0].Acknowledge(handled)
	}); err != nil {
		t.Fatal(err)
	}

	err = adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Reviews[0] = stale.Reviews[0]
		return set, set.Reviews[0].Acknowledge(handled.AddDate(0, 0, 1))
	})

	if stale.Reviews[0].Version != 1 || !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale version = %d, error = %v", stale.Reviews[0].Version, err)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil || got.Reviews[0].Version != 2 || !got.Reviews[0].HandledUntil.Equal(handled) {
		t.Fatalf("review changed after conflict: %#v, %v", got.Reviews, err)
	}
}

func TestSQLiteState_AC9_最初のPlans書き込みが競合したらErrVersionConflictになりチケットもentryも残さない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	empty, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)
	waiting := newTestTicket(t, "t2", "2", ticket.Waiting)
	item, err := plan.NewPlan("t2", nil, []string{"b.go"})
	if err != nil {
		t.Fatal(err)
	}
	request, err := queue.NewForkRequest("feat", "", "")
	if err != nil {
		t.Fatal(err)
	}
	entry, err := queue.NewQueueEntry("entry-2", "t2", request)
	if err != nil {
		t.Fatal(err)
	}

	err = adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Plans = empty.Plans
		if _, err := set.Plans.Add(item, plan.NewExistingPaths(nil)); err != nil {
			return set, err
		}
		set.Tickets = append(set.Tickets, waiting)
		set.QueueEntries = append(set.QueueEntries, entry)
		return set, nil
	})

	if empty.Plans.Version != 0 || !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale plans version = %d, error = %v", empty.Plans.Version, err)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tickets) != 1 || got.Tickets[0].ID != "t1" || len(got.QueueEntries) != 1 || got.QueueEntries[0].TicketID != "t1" ||
		len(got.Plans.Items) != 1 || got.Plans.Items[0].TicketID != "t1" || got.Plans.Version != 1 {
		t.Fatalf("partial update persisted: %#v", got)
	}
}

func TestSQLiteStateはチケットを消す書き込みを拒否する(t *testing.T) {
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)

	err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Tickets = nil
		set.Plans = plan.NewPlans()
		set.QueueEntries = nil
		return set, nil
	})

	if err == nil || !strings.Contains(err.Error(), "cannot be deleted") {
		t.Fatalf("error = %v", err)
	}
}

func TestSQLiteStateは知らないチケットを指すPlanとQueueEntryとCellGroupを拒否する(t *testing.T) {
	adapter := newTestAdapter(t)
	group, commander := persistedTicketCell(t, "group-1", "commander-1", "1", "missing")
	entry, _ := queue.NewQueueEntry("e1", "missing", queue.ForkRequest{Template: "feat"})
	item, _ := plan.NewPlan("missing", nil, []string{"a.go"})
	for name, change := range map[string]func(*usecase.CellSet){
		"group": func(set *usecase.CellSet) {
			set.Groups, set.Commanders = append(set.Groups, group), append(set.Commanders, commander)
		},
		"queue entry": func(set *usecase.CellSet) { set.QueueEntries = append(set.QueueEntries, entry) },
		"plan":        func(set *usecase.CellSet) { _, _ = set.Plans.Add(item, plan.NewExistingPaths(nil)) },
	} {
		err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
			change(&set)
			return set, nil
		})
		if err == nil || !strings.Contains(err.Error(), "unknown ticket") {
			t.Fatalf("%s: error = %v", name, err)
		}
	}
}

func TestSQLiteStateは保存済みのQueueEntryの書き換えを拒否する(t *testing.T) {
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t1", "1", []string{"a.go"}, nil)

	err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		set.QueueEntries[0].Request.Template = "changed"
		return set, nil
	})

	if err == nil || !strings.Contains(err.Error(), "cannot change") {
		t.Fatalf("error = %v", err)
	}
}

func TestQueueViewQuery_AC11_チケットのタイトルとステータスで待ちと実行中と待っている相手を返す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	views, err := adapter.ListQueueViews(ctx)
	if err != nil || len(views) != 0 {
		t.Fatalf("views = %#v, %v", views, err)
	}
	enqueueState(t, adapter, "t1", "1", nil, []string{"internal/new.go"})
	enqueueState(t, adapter, "t2", "2", []string{"internal/new.go", "README.md"}, nil)
	startState(t, adapter, "t1", "1")

	views, err = adapter.ListQueueViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	want := []query.QueueView{
		{Issue: "1", Title: "title of 1", State: query.QueueStateRunning, Modify: []string{}, Create: []string{"internal/new.go"}},
		{Issue: "2", Title: "title of 2", State: query.QueueStateWaiting, BlockedBy: []string{"1"}, Modify: []string{"internal/new.go", "README.md"}, Create: []string{}},
	}
	if !reflect.DeepEqual(views, want) {
		t.Fatalf("views = %#v, want %#v", views, want)
	}
	paths, err := adapter.ListPlannedPaths(ctx, "internal/")
	if err != nil {
		t.Fatal(err)
	}
	wantPaths := []query.PlannedPathView{
		{Kind: query.PlannedPathCreate, Path: "internal/new.go", Issue: "1", Title: "title of 1"},
		{Kind: query.PlannedPathModify, Path: "internal/new.go", Issue: "2", Title: "title of 2"},
	}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("paths = %#v, want %#v", paths, wantPaths)
	}
	all, err := adapter.ListPlannedPaths(ctx, "")
	if err != nil || len(all) != 3 || all[0].Path != "README.md" {
		t.Fatalf("all = %#v, %v", all, err)
	}
}
