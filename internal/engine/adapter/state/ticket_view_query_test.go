package state

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

func saveTicketWithCell(t *testing.T, adapter SQLiteCellAdapter, stored ticket.DevelopmentTicket) {
	t.Helper()
	group, commander := persistedTicketCell(t, "group-"+stored.Issue, "commander-"+stored.Issue, stored.Issue, stored.ID)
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
		summary := view.Issue + ":" + strings.Join(view.BlockedBy, ",")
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
		{Issue: "901", Title: "title of 901"},
		{Issue: "902", Title: "title of 902", BlockedBy: []string{"901"}},
	}
	if !reflect.DeepEqual(views, want) {
		t.Fatalf("views = %#v, want %#v", views, want)
	}
}

func TestListTicketViews_AC1_開始済みのチケットにCellを付け塞ぐissueを入れない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	enqueueState(t, adapter, "t40", "40", []string{"a.go"}, nil)
	enqueueState(t, adapter, "t41", "41", []string{"a.go"}, nil)
	startState(t, adapter, "t40", "40")

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := ticketViewSummaries(views), []string{"40::40", "41:40"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summaries = %v, want %v", got, want)
	}
	if views[0].Cell.Directory != filepath.Join(".paracell", "cells", "40") {
		t.Fatalf("cell directory = %q", views[0].Cell.Directory)
	}
	if views[0].Cell.Label != "title of 40" || views[0].Cell.Template != "feat" || !views[0].IsStarted() || views[1].IsStarted() {
		t.Fatalf("views = %#v, cell = %#v", views, views[0].Cell)
	}
}

func TestListTicketViews_AC1_チケットを消したCellはチケットのないCellとして出す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveTicketWithCell(t, adapter, newTestTicket(t, "t40", "40"))
	deleteStoredTicket(t, adapter, "t40")

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := ticketViewSummaries(views), []string{"::40"}; !reflect.DeepEqual(got, want) || views[0].HasTicket() || views[0].Cell.Label != "40" {
		t.Fatalf("summaries = %v, want %v, views = %#v", got, want, views)
	}
}

func TestListTicketViews_AC5_チケットのないCellをチケットの後ろにCellの順で出す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveUnticketedCell(t, adapter, "600")
	saveTicketWithCell(t, adapter, newTestTicket(t, "t40", "40"))
	saveUnticketedCell(t, adapter, "500")
	enqueueState(t, adapter, "t901", "901", []string{"a.go"}, nil)

	views, err := adapter.ListTicketViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := ticketViewSummaries(views), []string{"40::40", "901:", "::600", "::500"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("summaries = %v, want %v", got, want)
	}
	if views[2].HasTicket() || views[2].Title != "" || views[2].Cell.Label != "600" {
		t.Fatalf("unticketed = %#v, cell = %#v", views[2], views[2].Cell)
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
