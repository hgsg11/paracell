package state

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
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

func TestListCellViewsは旧cellsテーブルから移した3つの形式の行を一覧の順で読む(t *testing.T) {
	ctx := context.Background()
	adapter := newLegacyStateAdapter(t,
		legacyRow{"new", "feat/44 api", 0, 1, cellGroupFormatRecord},
		legacyRow{"cur", "43", 1, 2, currentGroupRecord},
		legacyRow{"old", "42", 2, 3, legacyGroupRecord},
	)

	views, err := adapter.ListCellViews(ctx)

	if err != nil {
		t.Fatal(err)
	}
	want := []query.CellView{
		{Name: "feat-44-api", Directory: filepath.Join(".paracell", "cells", "feat-44-api"), Label: "feat-44-api", Template: "feat", Status: "ready", CreationStatus: "creating"},
		{Name: "43", Directory: filepath.Join(".paracell", "cells", "43"), Label: "43", Template: "feat", Status: "pending", CreationStatus: "failed", FailedStage: "containers", LastError: "docker failed"},
		{Name: "42", Directory: filepath.Join(".paracell", "cells", "42"), Label: "42", Template: "feat", Status: "pending", CreationStatus: "ready"},
	}
	if !reflect.DeepEqual(views, want) {
		t.Fatalf("views = %#v, want %#v", views, want)
	}
}

func TestListCellViews_AC8_チケットのタイトルをラベルにする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	stored := newTestTicket(t, "ticket-1", "42")
	group, commander := persistedTicketCell(t, "group-1", "commander-1", "42", stored.ID)
	forkedGroup, forked := persistedTestCell(t, "group-2", "commander-2", "43")
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Tickets = append(set.Tickets, stored)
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
	if len(views) != 2 || views[0].Label != stored.Title || views[0].Name != "42" {
		t.Fatalf("ticket view = %#v", views)
	}
	if views[1].Label != "43" {
		t.Fatalf("forked view = %#v", views[1])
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

func TestListCellViewsは移行できない旧行をエラーにする(t *testing.T) {
	adapter := newLegacyStateAdapter(t, legacyRow{"broken", "42", 0, 1, `{"commander":`})

	_, err := adapter.ListCellViews(context.Background())

	if err == nil || !strings.Contains(err.Error(), `"broken"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestListCellViewsはCommanderCellのないCellGroupをCellGroupのIDつきのエラーにする(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	if err := adapter.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := adapter.open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO cell_groups (id, ticket_id, issue, project, template, source_driver, container_driver, notification_driver, creation_status, failed_stage, last_error, version)
		VALUES ('orphan', '', '42', 'sample', 'feat', 'git', 'none', 'none', 'ready', '', '', 1)`); err != nil {
		t.Fatal(err)
	}

	_, err = adapter.ListCellViews(ctx)

	if err == nil || !strings.Contains(err.Error(), `CellGroup "orphan" has no CommanderCell`) {
		t.Fatalf("error = %v", err)
	}
}
