package state

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/query"
	"github.com/hgsg11/paracell/internal/usecase"
)

func saveTicketWithCell(t *testing.T, adapter SQLiteCellAdapter, stored ticket.DevelopmentTicket) {
	t.Helper()
	group, commander := persistedTestCell(t, "group-"+stored.Issue, "commander-"+stored.Issue, stored.Issue)
	group.TicketID = stored.ID
	if err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Tickets = append(set.Tickets, stored)
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func saveUnticketedCell(t *testing.T, adapter SQLiteCellAdapter, issue string) {
	t.Helper()
	group, commander := persistedTestCell(t, "group-"+issue, "commander-"+issue, issue)
	if err := adapter.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func deleteStoredTicket(t *testing.T, adapter SQLiteCellAdapter, ticketID string) {
	t.Helper()
	db, err := adapter.open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), "DELETE FROM tickets WHERE id = ?", ticketID); err != nil {
		t.Fatal(err)
	}
}

func ticketViewSummaries(views []query.TicketView) []string {
	var summaries []string
	for _, view := range views {
		summary := view.Issue + ":" + view.Status + ":" + strings.Join(view.BlockedBy, ",")
		if view.Cell != nil {
			summary += ":" + view.Cell.Name
		}
		summaries = append(summaries, summary)
	}
	return summaries
}

func TestListTicketViewsはStateが空なら空のスライスを返す(t *testing.T) {
	views, err := newTestAdapter(t).ListTicketViews(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if views == nil || len(views) != 0 {
		t.Fatalf("views = %#v", views)
	}
}

func TestListTicketViews_AC1_AC2_待機中のチケットだけでも登録順に出し塞ぐPlanのissueを入れる(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t901", "901", []string{"a.go"}, nil)
	enqueueState(t, adapter, "t902", "902", []string{"a.go"}, nil)

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	want := []query.TicketView{
		{Issue: "901", Title: "title of 901", Status: "waiting"},
		{Issue: "902", Title: "title of 902", Status: "waiting", BlockedBy: []string{"901"}},
	}
	if !reflect.DeepEqual(views, want) {
		t.Fatalf("views = %#v, want %#v", views, want)
	}
}

func TestListTicketViews_AC3_チケットのステータスとCellを持ち終端だけを終わったとする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveTicketWithCell(t, adapter, newTestTicket(t, "t40", "40", ticket.Implementing))
	saveTicketWithCell(t, adapter, newTestTicket(t, "t41", "41", ticket.InReview))
	saveTicketWithCell(t, adapter, newTestTicket(t, "t42", "42", ticket.Merged))
	saveTicketWithCell(t, adapter, newTestTicket(t, "t43", "43", ticket.Excluded))

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := ticketViewSummaries(views), []string{"40:implementing::40", "41:in_review::41", "42:merged::42", "43:excluded::43"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summaries = %v, want %v", got, want)
	}
	var finished []bool
	for _, view := range views {
		finished = append(finished, view.Finished)
	}
	if want := []bool{false, false, true, true}; !reflect.DeepEqual(finished, want) {
		t.Fatalf("finished = %v, want %v", finished, want)
	}
	if views[0].Cell.Label != "title of 40" || views[0].Cell.Template != "feat" {
		t.Fatalf("cell = %#v", views[0].Cell)
	}
}

func TestListTicketViews_AC4_終端のチケットはCellをcleanすると出さない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveTicketWithCell(t, adapter, newTestTicket(t, "t42", "42", ticket.Merged))
	saveTicketWithCell(t, adapter, newTestTicket(t, "t43", "43", ticket.Excluded))
	before, err := adapter.ListTicketViews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Groups, set.Commanders = set.Groups[1:], set.Commanders[1:]
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	after, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got := ticketViewSummaries(before); !reflect.DeepEqual(got, []string{"42:merged::42", "43:excluded::43"}) {
		t.Fatalf("before = %v", got)
	}
	if got := ticketViewSummaries(after); !reflect.DeepEqual(got, []string{"43:excluded::43"}) {
		t.Fatalf("after = %v", got)
	}
}

func TestListTicketViews_AC5_チケットのないCellをチケットの後ろにCellの順で出す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveUnticketedCell(t, adapter, "600")
	saveTicketWithCell(t, adapter, newTestTicket(t, "t40", "40", ticket.Implementing))
	saveUnticketedCell(t, adapter, "500")
	enqueueState(t, adapter, "t901", "901", []string{"a.go"}, nil)

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := ticketViewSummaries(views), []string{"40:implementing::40", "901:waiting:", ":::600", ":::500"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summaries = %v, want %v", got, want)
	}
	if views[2].HasTicket() || views[2].Title != "" || views[2].Finished || views[2].Cell.Label != "600" {
		t.Fatalf("unticketed = %#v, cell = %#v", views[2], views[2].Cell)
	}
}

func TestListTicketViewsはCellのチケットが保存されていなければNotFoundを返す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveTicketWithCell(t, adapter, newTestTicket(t, "t40", "40", ticket.Implementing))
	deleteStoredTicket(t, adapter, "t40")

	_, err := adapter.ListTicketViews(ctx)

	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestListTicketViewsは塞ぐPlanのチケットが保存されていなければNotFoundを返す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t901", "901", []string{"a.go"}, nil)
	enqueueState(t, adapter, "t902", "902", []string{"a.go"}, nil)
	deleteStoredTicket(t, adapter, "t901")

	_, err := adapter.ListTicketViews(ctx)

	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestListTicketViews_AC8_レビュー中のチケットのCellにPR番号を付ける(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	reviewing := newTestTicket(t, "t41", "41", ticket.InReview)
	saveTicketWithCell(t, adapter, reviewing)
	saveTicketWithCell(t, adapter, newTestTicket(t, "t40", "40", ticket.Implementing))
	rev, err := review.NewReview("review-1", reviewing.ID, []review.PullRequestRef{{TargetCellID: "t-api", Number: "180"}, {TargetCellID: "t-web", Number: "12"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Reviews = append(set.Reviews, rev)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(views[0].Cell.PullRequests, []string{"180", "12"}) || views[1].Cell.PullRequests != nil {
		t.Fatalf("pull requests = %v, %v", views[0].Cell.PullRequests, views[1].Cell.PullRequests)
	}
}

func TestListTicketViewsは読めないチケットのステータスをチケットIDつきのエラーにする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t901", "901", []string{"a.go"}, nil)
	db, err := adapter.open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE tickets SET status = ? WHERE id = ?", "unknown", "t901"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	views, err := adapter.ListTicketViews(ctx)

	if err == nil || !strings.Contains(err.Error(), `ticket "t901"`) || views != nil {
		t.Fatalf("views = %#v, error = %v", views, err)
	}
}
