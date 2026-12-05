package state

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/query"
	"github.com/hgsg11/paracell/internal/usecase"
)

func TestListCellViewsはCellがなければ空のスライスを返す(t *testing.T) {
	views, err := newTestAdapter(t).ListCellViews(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if views == nil || len(views) != 0 {
		t.Fatalf("views = %#v", views)
	}
}

func TestListCellViewsは3つの形式の行を一覧の順で読む(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	group, commander := persistedTestCell(t, "group-id", "new", "feat/44 api")
	group.BeginCreation()
	if err := adapter.SaveCells(ctx, []cell.CellGroup{group}, []cell.CommanderCell{commander}); err != nil {
		t.Fatal(err)
	}
	insertRawRow(t, adapter, "cur", "43", 1, 2, currentGroupRecord)
	insertRawRow(t, adapter, "old", "42", 2, 3, legacyGroupRecord)
	views, err := adapter.ListCellViews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []query.CellView{
		{Name: "feat-44-api", Label: "feat-44-api", Template: "feat", Status: "ready", CreationStatus: "creating"},
		{Name: "43", Label: "43", Template: "feat", Status: "pending", CreationStatus: "failed", FailedStage: "containers", LastError: "docker failed"},
		{Name: "42", Label: "42", Template: "feat", Status: "pending", CreationStatus: "ready"},
	}
	if !reflect.DeepEqual(views, want) {
		t.Fatalf("views = %#v, want %#v", views, want)
	}
}

func TestListCellViews_AC11_チケットのタイトルをラベルにしチケットのステータスを進み具合にする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	reviewing := newTestTicket(t, "ticket-1", "42", ticket.InReview)
	group, commander := persistedTestCell(t, "group-1", "commander-1", "42")
	group.TicketID = reviewing.ID
	forkedGroup, forked := persistedTestCell(t, "group-2", "commander-2", "43")
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Tickets = append(set.Tickets, reviewing)
		set.Groups = append(set.Groups, group, forkedGroup)
		set.Commanders = append(set.Commanders, commander, forked)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	views, err := adapter.ListCellViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 || views[0].Label != reviewing.Title || views[0].Progress != "in_review" || views[0].Name != "42" {
		t.Fatalf("ticket view = %#v", views)
	}
	if views[1].Label != "43" || views[1].Progress != "" {
		t.Fatalf("forked view = %#v", views[1])
	}
}

func TestListCellViewsはマージ済みと実装対象外のチケットのCellだけを終わったとする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	statuses := []ticket.TicketStatus{ticket.Implementing, ticket.InReview, ticket.Merged, ticket.Excluded}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		for i, status := range statuses {
			number := strconv.Itoa(40 + i)
			stored := newTestTicket(t, "ticket-"+number, number, status)
			group, commander := persistedTestCell(t, "group-"+number, "commander-"+number, number)
			group.TicketID = stored.ID
			set.Tickets = append(set.Tickets, stored)
			set.Groups = append(set.Groups, group)
			set.Commanders = append(set.Commanders, commander)
		}
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	views, err := adapter.ListCellViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	var finished []bool
	for _, view := range views {
		finished = append(finished, view.Finished)
	}
	if want := []bool{false, false, true, true}; !reflect.DeepEqual(finished, want) {
		t.Fatalf("finished = %v, want %v", finished, want)
	}
}

func TestListCellViewsは読めないチケットのステータスをチケットIDつきのエラーにする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		stored := newTestTicket(t, "ticket-42", "42", ticket.Implementing)
		group, commander := persistedTestCell(t, "group-42", "commander-42", "42")
		group.TicketID = stored.ID
		set.Tickets = append(set.Tickets, stored)
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	db, err := adapter.open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE tickets SET status = ? WHERE id = ?", "unknown", "ticket-42"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	views, err := adapter.ListCellViews(ctx)

	if err == nil || !strings.Contains(err.Error(), `ticket "ticket-42"`) || views != nil {
		t.Fatalf("views = %#v, error = %v", views, err)
	}
}

func TestListCellViewsは作成に失敗したCellだけに失敗段階とエラーを入れる(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	failedGroup, failed := persistedTestCell(t, "failed-group", "failed", "42")
	failedGroup.FailCreation(cell.CreationStageWorkspace, errors.New("tmux failed"))
	readyGroup, ready := persistedTestCell(t, "ready-group", "ready", "43")
	if err := adapter.SaveCells(ctx, []cell.CellGroup{failedGroup, readyGroup}, []cell.CommanderCell{failed, ready}); err != nil {
		t.Fatal(err)
	}
	views, err := adapter.ListCellViews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 || views[0].FailedStage != "workspace" || views[0].LastError != "tmux failed" || views[0].Label != "42" || views[0].Name != "42" {
		t.Fatalf("failed view = %#v", views)
	}
	if views[1].FailedStage != "" || views[1].LastError != "" || views[1].Label != "43" || views[1].CreationStatus != "ready" {
		t.Fatalf("ready view = %#v", views[1])
	}
}

func TestListCellViewsは読めない行をエラーにする(t *testing.T) {
	adapter := newTestAdapter(t)
	insertRawRow(t, adapter, "broken", "42", 0, 1, `{"commander":`)
	if _, err := adapter.ListCellViews(context.Background()); err == nil || !strings.Contains(err.Error(), `"broken"`) {
		t.Fatalf("error = %v", err)
	}
	other := newTestAdapter(t)
	insertRawRow(t, other, "old", "42", 0, 9, legacyGroupRecord)
	if _, err := other.ListCellViews(context.Background()); err == nil {
		t.Fatal("record whose version differs from its row was listed")
	}
}
