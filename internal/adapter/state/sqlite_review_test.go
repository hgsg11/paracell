package state

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/usecase"
)

func TestSQLiteStateはReviewを保存しHandledUntilを進めチケットの終了と同じ更新で消す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	group, commander := persistedTestCell(t, "group-1", "commander-1", "175")
	implementing := newTestTicket(t, "ticket-1", "175", ticket.Implementing)
	group.TicketID = implementing.ID
	rev, err := review.NewReview("review-1", implementing.ID, []review.PullRequestRef{{TargetCellID: "t-api", Number: "180"}, {TargetCellID: "t-web", Number: "12"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Tickets = append(set.Tickets, implementing)
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		set.Reviews = append(set.Reviews, rev)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Reviews) != 1 || loaded.Reviews[0].TicketID != "ticket-1" || loaded.Reviews[0].Version != 1 || !reflect.DeepEqual(loaded.Reviews[0].PullRequests, rev.PullRequests) || !loaded.Reviews[0].HandledUntil.IsZero() {
		t.Fatalf("reviews = %#v", loaded.Reviews)
	}
	views, err := adapter.ListCellViews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(views[0].PullRequests, []string{"180", "12"}) {
		t.Fatalf("view pull requests = %v", views[0].PullRequests)
	}

	at := time.Date(2026, 11, 23, 10, 0, 0, 123, time.FixedZone("JST", 9*60*60))
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		if err := set.Reviews[0].Acknowledge(at); err != nil {
			return usecase.CellSet{}, err
		}
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err = adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Reviews[0].HandledUntil.Equal(at) || loaded.Reviews[0].Version != 2 {
		t.Fatalf("handled until = %s, want %s", loaded.Reviews[0].HandledUntil, at)
	}

	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Reviews[0].PullRequests = []review.PullRequestRef{{TargetCellID: "t-api", Number: "999"}}
		return set, nil
	}); err == nil || !strings.Contains(err.Error(), "cannot change") {
		t.Fatalf("changing pull requests: %v", err)
	}

	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		if err := set.Tickets[0].Merged(); err != nil {
			return usecase.CellSet{}, err
		}
		set.Reviews = nil
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err = adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Reviews) != 0 || loaded.Tickets[0].Status != ticket.Merged {
		t.Fatalf("state = %#v", loaded)
	}
	views, err = adapter.ListCellViews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(views[0].PullRequests) != 0 {
		t.Fatalf("view pull requests = %v", views[0].PullRequests)
	}
}

func TestSQLiteStateはチケットのないReviewと2つ目のReviewを拒否する(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	implementing := newTestTicket(t, "ticket-1", "175", ticket.Implementing)
	newReview := func(id string, ticketID string) review.Review {
		r, err := review.NewReview(id, ticketID, []review.PullRequestRef{{TargetCellID: "t", Number: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for name, reviews := range map[string][]review.Review{
		"unknown ticket": {newReview("r1", "missing")},
		"two reviews":    {newReview("r1", implementing.ID), newReview("r2", implementing.ID)},
	} {
		err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
			set.Tickets = append(set.Tickets, implementing)
			set.Reviews = reviews
			return set, nil
		})
		if err == nil {
			t.Fatalf("%s: no error", name)
		}
	}
}
