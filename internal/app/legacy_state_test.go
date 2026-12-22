package app

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/adapter/state"
)

const legacyAppCellRecord = `{
 "cellGroup": {"id":"group-1","ticketId":"ticket-1","issue":"123","project":"myapp","template":"default","notificationDriver":"none","sourceDriver":"git","containerDriver":"none","creation":{"status":"ready","failedStage":"","lastError":""}},
 "commander": {"id":"cell-1","cellGroupId":"group-1","workspace":{"driver":"tmux","windows":[]},"status":"pending"},
 "targets": [],
 "dependencies": []
}`

const legacyCommanderAppCellRecord = `{
 "commander": {
  "version": 4, "id": "cell-1", "issue": "123", "project": "myapp", "template": "default",
  "workspace": {"Driver":"tmux","Windows":[]},
  "targets":["cell-api"], "dependencies":["cell-db"], "sourceDriver":"git", "containerDriver":"docker", "notificationDriver":"",
  "creation":{"Status":"ready"}, "status":"pending"
 },
 "targets":[{"ID":"cell-api","CommanderID":"cell-1","Name":"api","Source":{"Path":".","Base":"main","Branch":"feat/123"}}],
 "dependencies":[{"ID":"cell-db","CommanderID":"cell-1","Name":"database","Container":{"SourceContainer":"postgres","Mode":"dependency","Network":["original"]}}]
}`

const legacyMembersAppCellRecord = `{
 "cellGroup": {"id":"group-1","ticketId":"ticket-1","issue":"123","project":"myapp","template":"default","notificationDriver":"none","sourceDriver":"git","containerDriver":"docker","creation":{"status":"ready","failedStage":"","lastError":""}},
 "commander": {"id":"cell-1","cellGroupId":"group-1","workspace":{"driver":"tmux","windows":[]},"status":"pending"},
 "targets": [{"id":"cell-api","cellGroupId":"group-1","name":"api","source":{"path":".","base":"main","branch":"feat/123"},"containers":[{"network":["net"],"sourceContainer":"web","mode":"target"}]}],
 "dependencies": [{"id":"cell-db","cellGroupId":"group-1","name":"database","container":{"network":["net"],"sourceContainer":"postgres","mode":"dependency"}}]
}`

func newLegacyStateProject(t *testing.T, ticketStatus string) (string, state.SQLiteCellAdapter) {
	t.Helper()
	return newLegacyStateProjectWithRecord(t, ticketStatus, legacyAppCellRecord)
}

func newLegacyStateProjectWithRecord(t *testing.T, ticketStatus string, record string) (string, state.SQLiteCellAdapter) {
	t.Helper()
	t.Setenv("PARACELL_ROOT", "")
	t.Setenv("PARACELL_CELL", "")
	dir := t.TempDir()
	bin := t.TempDir()
	scripts := map[string]string{
		"tmux":   "#!/bin/sh\nexit 0\n",
		"git":    "#!/bin/sh\nexit 0\n",
		"docker": "#!/bin/sh\nif [ \"$1\" = ps ]; then echo container-id; fi\nexit 0\n",
	}
	for command, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, command), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	config := "project: {name: myapp}\nproviders: {source: git, workspace: tmux, review: github}\ntemplates:\n  default:\n    commanderCell:\n      name: workspace\n      workspace:\n        windows: []\n"
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".paracell", "state.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE cells (id TEXT PRIMARY KEY, issue TEXT NOT NULL UNIQUE, position INTEGER NOT NULL UNIQUE, version INTEGER NOT NULL, record BLOB NOT NULL)`,
		`CREATE TABLE tickets (id TEXT PRIMARY KEY, issue TEXT NOT NULL, title TEXT NOT NULL, status TEXT NOT NULL, version INTEGER NOT NULL)`,
		`CREATE TABLE plans (id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL)`,
		`CREATE TABLE plan_items (ticket_id TEXT PRIMARY KEY, sequence INTEGER NOT NULL UNIQUE)`,
		`CREATE TABLE plan_item_paths (ticket_id TEXT NOT NULL REFERENCES plan_items(ticket_id) ON DELETE CASCADE, position INTEGER NOT NULL, kind TEXT NOT NULL CHECK (kind IN ('modify', 'create')), path TEXT NOT NULL, PRIMARY KEY (ticket_id, position), UNIQUE (ticket_id, path))`,
		`CREATE TABLE queue_entries (id TEXT PRIMARY KEY, ticket_id TEXT NOT NULL UNIQUE, template TEXT NOT NULL, prefix TEXT NOT NULL, command TEXT NOT NULL, version INTEGER NOT NULL)`,
		`CREATE TABLE reviews (id TEXT PRIMARY KEY, ticket_id TEXT NOT NULL UNIQUE, handled_until TEXT NOT NULL, version INTEGER NOT NULL)`,
		`CREATE TABLE review_pull_requests (review_id TEXT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE, position INTEGER NOT NULL, target_cell_id TEXT NOT NULL, number TEXT NOT NULL, PRIMARY KEY (review_id, position), UNIQUE (review_id, target_cell_id))`,
		`INSERT INTO tickets VALUES ('ticket-2', '124', 'waiting title', 'waiting', 1)`,
		`INSERT INTO plans VALUES (1, 2)`,
		`INSERT INTO plan_items VALUES ('ticket-1', 1), ('ticket-2', 2)`,
		`INSERT INTO plan_item_paths VALUES ('ticket-1', 0, 'modify', 'a.go'), ('ticket-2', 0, 'modify', 'a.go')`,
		`INSERT INTO queue_entries VALUES ('entry-2', 'ticket-2', 'default', '', '', 1)`,
		`INSERT INTO reviews VALUES ('review-1', 'ticket-1', '2026-12-01T00:00:00Z', 2)`,
		`INSERT INTO review_pull_requests VALUES ('review-1', 0, 'cell-api', '180')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("INSERT INTO tickets VALUES ('ticket-1', '123', 'legacy title', ?, 3)", ticketStatus); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO cells VALUES ('cell-1', '123', 0, 4, ?)", []byte(record)); err != nil {
		t.Fatal(err)
	}
	return dir, state.SQLiteCellAdapter{Path: path}
}

func TestRun_AC5_Lsで2_0_0のstateを移行して一覧し待っているチケットを見せる(t *testing.T) {
	dir, _ := newLegacyStateProject(t, "in_review")

	output, err := captureStdout(func() error { _, err := run(context.Background(), []string{"ls"}, dir); return err })

	if err != nil {
		t.Fatalf("ls error = %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tFAILED_STAGE\tLAST_ERROR\nlegacy title\tdefault\tready\tpending\t-\t-\n\nWAITING\tTITLE\tBLOCKED_BY\n124\twaiting title\t123\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRun_AC5_Startで2_0_0のstateのマージ済みのチケットを消し待っていたチケットを開始しCellは残す(t *testing.T) {
	dir, store := newLegacyStateProjectWithRecord(t, "merged", legacyMembersAppCellRecord)

	output, err := captureStdout(func() error { _, err := run(context.Background(), []string{"start", "124"}, dir); return err })

	if err != nil || output != "started 124\n" {
		t.Fatalf("start output = %q, err = %v", output, err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Tickets) != 1 || set.Tickets[0].Issue != "124" || len(set.Plans.Items) != 1 {
		t.Fatalf("set = %#v, %v", set, err)
	}
	if len(set.Groups) != 2 || set.Groups[0].Issue() != "123" || len(set.Targets) != 1 || len(set.Dependencies) != 1 {
		t.Fatalf("groups = %#v, targets = %#v, dependencies = %#v", set.Groups, set.Targets, set.Dependencies)
	}
}

func TestRun_AC5_Startで2_0_0のstateの実装中のチケットを残し後続を待たせる(t *testing.T) {
	dir, store := newLegacyStateProject(t, "implementing")

	output, err := captureStdout(func() error { _, err := run(context.Background(), []string{"start", "124"}, dir); return err })

	if err == nil || !strings.Contains(err.Error(), "waits for issues 123") || output != "" {
		t.Fatalf("start output = %q, err = %v", output, err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Tickets) != 2 || len(set.Groups) != 1 || len(set.QueueEntries) != 2 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC5_Startで2_0_0のstateの実装中のチケットのCellを片付けたあともう一度開始する(t *testing.T) {
	dir, store := newLegacyStateProject(t, "implementing")
	if _, err := run(context.Background(), []string{"clean", "123"}, dir); err != nil {
		t.Fatalf("clean error = %v", err)
	}

	output, err := captureStdout(func() error { _, err := run(context.Background(), []string{"start", "123"}, dir); return err })

	if err != nil || output != "started 123\n" {
		t.Fatalf("start output = %q, err = %v", output, err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups) != 1 || set.Groups[0].Issue() != "123" || set.Groups[0].Template() != "default" {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC2_Cleanで旧形式のcells行から移したCellを消しチケットは残す(t *testing.T) {
	dir, store := newLegacyStateProject(t, "implementing")

	_, err := run(context.Background(), []string{"clean", "123"}, dir)

	if err != nil {
		t.Fatalf("clean error = %v", err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups)+len(set.Commanders)+len(set.Targets)+len(set.Dependencies) != 0 || len(set.Tickets) != 2 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC2_Cleanで旧commander形式のcells行から移したTargetとDependencyを持つCellをすべて消す(t *testing.T) {
	dir, store := newLegacyStateProjectWithRecord(t, "merged", legacyCommanderAppCellRecord)

	_, err := run(context.Background(), []string{"clean", "123"}, dir)

	if err != nil {
		t.Fatalf("clean error = %v", err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups)+len(set.Commanders)+len(set.Targets)+len(set.Dependencies) != 0 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC4_未知のdriver名を持つCellもLsで一覧し操作したときだけCellとdriverが分かるエラーにする(t *testing.T) {
	dir, store := newLegacyStateProject(t, "implementing")
	if _, err := store.LoadCells(context.Background()); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", store.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE cell_groups SET source_driver = 'svn'"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	list, listErr := captureStdout(func() error { _, err := run(context.Background(), []string{"ls"}, dir); return err })
	_, cleanErr := run(context.Background(), []string{"clean", "123"}, dir)

	if listErr != nil || !strings.Contains(list, "\nlegacy title\tdefault\t") {
		t.Fatalf("ls output = %q, err = %v", list, listErr)
	}
	if cleanErr == nil || !strings.Contains(cleanErr.Error(), `cell 123: unsupported source driver "svn"`) {
		t.Fatalf("clean error = %v", cleanErr)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups) != 1 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}
