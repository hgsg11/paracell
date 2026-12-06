package app

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/state"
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
	config := "project: {name: myapp}\nproviders: {source: git, workspace: tmux}\ntemplates: {}\n"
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

func TestRun_AC2_Lsで旧形式のcells行を持つstateを移行して一覧する(t *testing.T) {
	dir, _ := newLegacyStateProject(t, "implementing")

	output, err := captureStdout(func() error { return Run(context.Background(), []string{"ls"}, dir) })

	if err != nil {
		t.Fatalf("ls error = %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\nlegacy title\tdefault\tready\tpending\timplementing\t-\t-\t-\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRun_AC2_Cleanで旧形式のcells行から移したCellを消す(t *testing.T) {
	dir, store := newLegacyStateProject(t, "merged")

	err := Run(context.Background(), []string{"clean", "123"}, dir)

	if err != nil {
		t.Fatalf("clean error = %v", err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups)+len(set.Commanders)+len(set.Targets)+len(set.Dependencies) != 0 || len(set.Tickets) != 1 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC2_Cleanで旧commander形式のcells行から移したTargetとDependencyを持つCellをすべて消す(t *testing.T) {
	dir, store := newLegacyStateProjectWithRecord(t, "merged", legacyCommanderAppCellRecord)

	err := Run(context.Background(), []string{"clean", "123"}, dir)

	if err != nil {
		t.Fatalf("clean error = %v", err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups)+len(set.Commanders)+len(set.Targets)+len(set.Dependencies) != 0 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC2_Syncで旧形式のcells行から移したTargetとDependencyを持つマージ済みのCellをすべて消す(t *testing.T) {
	dir, store := newLegacyStateProjectWithRecord(t, "merged", legacyMembersAppCellRecord)

	output, err := captureStdout(func() error { return Run(context.Background(), []string{"sync"}, dir) })

	if err != nil || output != "cleaned 123\n" {
		t.Fatalf("sync output = %q, err = %v", output, err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups)+len(set.Commanders)+len(set.Targets)+len(set.Dependencies) != 0 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC2_Syncで旧形式のcells行から移したマージ済みのCellを消す(t *testing.T) {
	dir, store := newLegacyStateProject(t, "merged")

	output, err := captureStdout(func() error { return Run(context.Background(), []string{"sync"}, dir) })

	if err != nil || output != "cleaned 123\n" {
		t.Fatalf("sync output = %q, err = %v", output, err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Groups)+len(set.Commanders)+len(set.Targets)+len(set.Dependencies) != 0 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC4_未知のdriver名を持つCellもLsで一覧し操作したときだけCellとdriverが分かるエラーにする(t *testing.T) {
	dir, store := newLegacyStateProject(t, "merged")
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

	list, listErr := captureStdout(func() error { return Run(context.Background(), []string{"ls"}, dir) })
	cleanErr := Run(context.Background(), []string{"clean", "123"}, dir)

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
