package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

const cellGroupFormatRecord = `{
 "cellGroup": {"id":"grp-new","ticketId":"","issue":"feat/44 api","project":"sample","template":"feat","notificationDriver":"tmux","sourceDriver":"git","containerDriver":"docker","creation":{"status":"creating","failedStage":"","lastError":""}},
 "commander": {"id":"new","cellGroupId":"grp-new","workspace":{"driver":"tmux","windows":[{"name":"agent","command":"codex implement"}]},"status":"ready"},
 "targets": [],
 "dependencies": []
}`

const currentGroupRecord = `{
 "commander": {
  "version": 2, "id": "cur",
  "cellGroup": {"ID":"grp","Note":"current note","Issue":"43","Project":"sample","Template":"feat","NotificationDriver":"tmux","SourceDriver":"git","ContainerDriver":"docker"},
  "workspace": {"Driver":"tmux","Windows":[{"Name":"agent","Command":"codex implement"}]},
  "creation": {"Status":"failed","FailedStage":"containers","LastError":"docker failed"},
  "status": "pending", "progress": "in_review"
 },
 "targets": [{"ID":"api","CellGroupID":"grp","Name":"api","Source":{"Path":".","Base":"main","Branch":"feat/43"},"Containers":[{"Network":["net"],"SourceContainer":"web","Mode":"target"}]}],
 "dependencies": [{"ID":"db","CellGroupID":"grp","Name":"database","Container":{"Network":["net"],"SourceContainer":"postgres","Mode":"dependency"}}]
}`

const legacyGroupRecord = `{
 "commander": {
  "version": 3, "id": "old", "issue": "42", "project": "sample", "note": "old note", "template": "feat",
  "workspace": {"Driver":"tmux","Windows":[{"Name":"agent","Command":"codex implement"}]},
  "targets":["old-api"], "dependencies":["old-db"], "sourceDriver":"git", "containerDriver":"docker",
  "creation":{"Status":"ready"}, "status":"pending", "progress":"merged"
 },
 "targets":[{"ID":"old-api","CommanderID":"old","Name":"api","Source":{"Path":".","Base":"main","Branch":"feat/42"},"Dependencies":["old-db"]}],
 "dependencies":[{"ID":"old-db","CommanderID":"old","Name":"database","Container":{"SourceContainer":"postgres","Mode":"dependency","Network":["original"]}}]
}`

type legacyRow struct {
	id       string
	issue    string
	position int
	version  uint64
	record   string
}

func newLegacyStateAdapter(t *testing.T, rows ...legacyRow) SQLiteCellAdapter {
	t.Helper()
	adapter := newTestAdapter(t)
	db, err := sql.Open("sqlite", adapter.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE cells (
		id TEXT PRIMARY KEY,
		issue TEXT NOT NULL UNIQUE,
		position INTEGER NOT NULL UNIQUE,
		version INTEGER NOT NULL,
		record BLOB NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if _, err := db.Exec("INSERT INTO cells VALUES (?, ?, ?, ?, ?)", row.id, row.issue, row.position, row.version, []byte(row.record)); err != nil {
			t.Fatal(err)
		}
	}
	return adapter
}

func hasTable(t *testing.T, adapter SQLiteCellAdapter, name string) bool {
	t.Helper()
	db, err := sql.Open("sqlite", adapter.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count == 1
}

func TestSQLiteState_AC2_旧cellsテーブルの3つの形式の行を版1の新テーブルへ移し旧テーブルを消す(t *testing.T) {
	ctx := context.Background()
	adapter := newLegacyStateAdapter(t,
		legacyRow{"cur", "43", 5, 2, currentGroupRecord},
		legacyRow{"old", "42", 7, 3, legacyGroupRecord},
		legacyRow{"new", "feat/44 api", 1, 9, cellGroupFormatRecord},
	)

	set, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if hasTable(t, adapter, "cells") {
		t.Fatal("the legacy cells table was kept")
	}
	if len(set.Groups) != 3 || set.Groups[0].ID() != "grp-new" || set.Groups[1].ID() != "grp" || set.Groups[2].ID() != "old" {
		t.Fatalf("groups = %#v", set.Groups)
	}
	for _, group := range set.Groups {
		if group.Version() != 1 {
			t.Fatalf("group %s version = %d", group.ID(), group.Version())
		}
	}
	for _, commander := range set.Commanders {
		if commander.Version() != 1 {
			t.Fatalf("commander %s version = %d", commander.ID(), commander.Version())
		}
	}
	for _, target := range set.Targets {
		if target.Version() != 1 {
			t.Fatalf("target %s version = %d", target.ID(), target.Version())
		}
	}
	for _, dependency := range set.Dependencies {
		if dependency.Version() != 1 {
			t.Fatalf("dependency %s version = %d", dependency.ID(), dependency.Version())
		}
	}
}

func TestSQLiteState_AC2_移行で実行中のCellの状態と作成状態とメンバーを保つ(t *testing.T) {
	ctx := context.Background()
	adapter := newLegacyStateAdapter(t, legacyRow{"cur", "43", 0, 2, currentGroupRecord}, legacyRow{"old", "42", 1, 3, legacyGroupRecord})

	set, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	current, legacy := set.Groups[0], set.Groups[1]
	if current.Issue() != "43" || current.NotificationDriver() != "tmux" || current.ContainerDriver() != "docker" ||
		current.Creation().Status() != cell.CreationFailed || current.Creation().FailedStage() != cell.CreationStageContainers || current.Creation().LastError() != "docker failed" {
		t.Fatalf("current-format CellGroup changed: %#v", current)
	}
	if legacy.Issue() != "42" || legacy.TicketID() != "" || legacy.NotificationDriver() != "none" || legacy.Creation().Status() != cell.CreationReady {
		t.Fatalf("legacy CellGroup changed: %#v", legacy)
	}
	for _, commander := range set.Commanders {
		if commander.Status() != cell.Pending || commander.Workspace().Driver() != "tmux" || commander.Workspace().Windows()[0].Command() != "codex implement" {
			t.Fatalf("CommanderCell changed: %#v", commander)
		}
	}
	if set.Commanders[1].CellGroupID() != "old" || set.Commanders[0].CellGroupID() != "grp" {
		t.Fatalf("commander groups = %q / %q", set.Commanders[0].CellGroupID(), set.Commanders[1].CellGroupID())
	}
	targets, dependencies := cell.SelectCellGroupMembersService("grp", set.Targets, set.Dependencies)
	if len(targets) != 1 || targets[0].Containers()[0].SourceContainer() != "web" || targets[0].Containers()[0].Network()[0] != "net" || dependencies[0].Container().SourceContainer() != "postgres" {
		t.Fatalf("current-format members = %#v / %#v", targets, dependencies)
	}
	targets, dependencies = cell.SelectCellGroupMembersService("old", set.Targets, set.Dependencies)
	source, ok := targets[0].Source()
	if len(targets) != 1 || !ok || source.Branch() != "feat/42" || dependencies[0].Container().Network()[0] != "original" {
		t.Fatalf("legacy members = %#v / %#v", targets, dependencies)
	}
}

func TestSQLiteState_AC2_移行した行を新しいテーブルで更新し版を進める(t *testing.T) {
	ctx := context.Background()
	adapter := newLegacyStateAdapter(t, legacyRow{"old", "42", 0, 3, legacyGroupRecord})

	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Commanders[0].MarkReady()
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	set, err := adapter.LoadCells(ctx)
	if err != nil || set.Commanders[0].Status() != cell.Ready || set.Commanders[0].Version() != 2 || set.Groups[0].Version() != 1 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestSQLiteState_AC2_移行できない旧行があれば旧テーブルを残しエラーにする(t *testing.T) {
	for name, row := range map[string]legacyRow{
		"broken JSON":       {"broken", "42", 0, 1, `{"commander":`},
		"version mismatch":  {"old", "42", 0, 9, legacyGroupRecord},
		"broken membership": {"old", "42", 0, 3, strings.Replace(legacyGroupRecord, `"CommanderID":"old"`, `"CommanderID":"other"`, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			adapter := newLegacyStateAdapter(t, row)

			_, err := adapter.LoadCells(context.Background())

			if err == nil || !strings.Contains(err.Error(), row.id) {
				t.Fatalf("error = %v", err)
			}
			if !hasTable(t, adapter, "cells") || hasTableRows(t, adapter, "cell_groups") {
				t.Fatal("a failed migration changed the state")
			}
		})
	}
}

func hasTableRows(t *testing.T, adapter SQLiteCellAdapter, table string) bool {
	t.Helper()
	if !hasTable(t, adapter, table) {
		return false
	}
	db, err := sql.Open("sqlite", adapter.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count > 0
}

func TestDecodeCellRecordは既存のTargetのコンテナを保ち行の版と違う版を拒否する(t *testing.T) {
	data, err := json.Marshal(map[string]any{
		"commander": map[string]any{
			"Version": 1, "ID": "commander", "CellGroup": map[string]any{
				"ID": "group", "Issue": "42", "Project": "sample", "Template": "feat",
				"SourceDriver": "git", "ContainerDriver": "docker", "NotificationDriver": "none",
			},
			"Workspace": map[string]any{"Driver": "tmux"}, "Creation": map[string]any{"Status": "ready"}, "Status": "ready",
		},
		"targets": []any{map[string]any{
			"ID": "target", "CellGroupID": "group", "Name": "app",
			"Container":    map[string]any{"Network": []string{"old-network"}, "SourceContainer": "web", "Mode": "target"},
			"Dependencies": []string{"dependency"},
		}},
		"dependencies": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := decodeLegacyCellRecord(data, 1)

	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Targets) != 1 || len(decoded.Targets[0].Containers) != 1 || decoded.Targets[0].Containers[0].SourceContainer != "web" {
		t.Fatalf("existing TargetCell container was lost: %#v", decoded.Targets)
	}
	if _, err := decodeLegacyCellRecord(data, 2); err == nil {
		t.Fatal("record version that differs from its row was accepted")
	}
}

func TestDecodeCellRecordは壊れた旧形式のメンバー関係を拒否する(t *testing.T) {
	for _, data := range []string{
		strings.Replace(legacyGroupRecord, `"CommanderID":"old"`, `"CommanderID":"other"`, 1),
		strings.Replace(legacyGroupRecord, `"targets":["old-api"]`, `"targets":["missing"]`, 1),
		strings.Replace(legacyGroupRecord, `"dependencies":["old-db"]`, `"dependencies":["missing"]`, 1),
	} {
		if _, err := decodeLegacyCellRecord([]byte(data), 3); err == nil {
			t.Fatal("broken legacy association accepted")
		}
	}
}
