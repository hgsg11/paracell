package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hgsg11/paracell/internal/adapter/provider"
	"github.com/hgsg11/paracell/internal/adapter/state"
	"github.com/hgsg11/paracell/internal/adapter/system"
	viewadapter "github.com/hgsg11/paracell/internal/adapter/view"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/query"
	"github.com/hgsg11/paracell/internal/usecase"
)

func TestMain(m *testing.M) {
	previousRoot, hadRoot := os.LookupEnv("PARACELL_ROOT")
	_ = os.Setenv("PARACELL_ROOT", "")
	code := m.Run()
	if hadRoot {
		_ = os.Setenv("PARACELL_ROOT", previousRoot)
	} else {
		_ = os.Unsetenv("PARACELL_ROOT")
	}
	os.Exit(code)
}

type prepareWorkspaceFactory struct {
	session *prepareWorkspace
}

func (f prepareWorkspaceFactory) Workspace(template.WorkspaceDriverType) (usecase.WorkspacePort, error) {
	return f.session, nil
}

type prepareWorkspace struct {
	prepared cell.WorkspaceResource
}

func (*prepareWorkspace) CreateWorkspace(context.Context, cell.WorkspaceResource) error { return nil }
func (*prepareWorkspace) CleanWorkspace(context.Context, cell.WorkspaceResource) error  { return nil }
func (s *prepareWorkspace) EnterCommand(ctx context.Context, resource cell.WorkspaceResource) (*exec.Cmd, error) {
	s.prepared = resource
	return exec.CommandContext(ctx, "tmux", "enter", resource.Name), nil
}
func (*prepareWorkspace) UpdateStatusLabel(context.Context, cell.WorkspaceResource) error {
	return nil
}
func (*prepareWorkspace) EnterWorkspace(context.Context, cell.WorkspaceResource) error { return nil }
func (*prepareWorkspace) EnterRootWorkspace(context.Context, string) error {
	return nil
}
func (*prepareWorkspace) ExitWorkspace(context.Context) error { return nil }

// appCell is an unsaved CellGroup and its CommanderCell.
type appCell struct {
	Group     cell.CellGroup
	Commander cell.CommanderCell
}

func appTestCell(id string, issue string, templateName string) appCell {
	if templateName == "" {
		templateName = "default"
	}
	sourceDriver, _ := template.NewSourceDriverType("git")
	workspaceDriver, _ := template.NewWorkspaceDriverType("tmux")
	group, _ := cell.NewCellGroup("group-"+id, issue, "myapp", templateName, sourceDriver, template.None, template.NoNotification, "")
	commander, _ := cell.NewCommanderCell(id, group.ID, cell.NewWorkspace(workspaceDriver, nil))
	return appCell{Group: group, Commander: commander}
}

func saveAppCells(store state.SQLiteCellAdapter, cells ...appCell) error {
	groups := make([]cell.CellGroup, 0, len(cells))
	commanders := make([]cell.CommanderCell, 0, len(cells))
	for _, c := range cells {
		groups = append(groups, c.Group)
		commanders = append(commanders, c.Commander)
	}
	return store.SaveCells(context.Background(), groups, commanders)
}

func TestRunEnterCmdはCell名からWorkspaceのEnterCommandを返す(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1000/default,123,0")
	enterCell := appTestCell("cell-1", "123", "default")
	store := state.NewSQLiteCellAdapter(filepath.Join(t.TempDir(), "state.db"))
	if err := saveAppCells(store, enterCell); err != nil {
		t.Fatal(err)
	}
	session := &prepareWorkspace{}
	cmd, err := runEnterCmd(context.Background(), store, prepareWorkspaceFactory{session: session}, "123")
	if err != nil {
		t.Fatalf("runEnterCmdでエラーが返った: %v", err)
	}
	wantArgs := []string{"tmux", "enter", enterCell.Group.WorkspaceName()}
	if !reflect.DeepEqual(cmd.Args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", cmd.Args, wantArgs)
	}
	if session.prepared.CellName != enterCell.Group.Name().Value {
		t.Fatalf("prepared resource = %#v, want cell %#v", session.prepared, enterCell)
	}
	if _, err := runEnterCmd(context.Background(), store, prepareWorkspaceFactory{session: session}, "missing"); err == nil {
		t.Fatal("unknown cell returned no error")
	}
}

func TestForkコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"fork", "123", "--template", "webapp"})

	if err != nil {
		t.Fatalf("fork解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandFork {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandFork)
	}
	if cmd.Issue != "123" {
		t.Fatalf("issue = %q, want %q", cmd.Issue, "123")
	}
	if cmd.Template != "webapp" {
		t.Fatalf("template = %q, want %q", cmd.Template, "webapp")
	}
}

func TestForkコマンドはPrefixを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"fork", "123", "--template", "fix", "--prefix", "feat"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Template != "fix" || cmd.Prefix != "feat" {
		t.Fatalf("command = %#v", cmd)
	}
}

func TestForkコマンドはcommand付きで解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"fork", "123", "--template", "webapp", "--command", "make test"})

	if err != nil {
		t.Fatalf("fork解析でエラーが返った: %v", err)
	}
	if cmd.Command != "make test" {
		t.Fatalf("command = %q, want %q", cmd.Command, "make test")
	}
}

func TestForkコマンドはOptionsの任意順序とNoteを解析できる(t *testing.T) {
	options := [][]string{
		{"--template", "webapp", "--command", "make test", "--note", "PostgreSQL案"},
		{"--template", "webapp", "--note", "PostgreSQL案", "--command", "make test"},
		{"--command", "make test", "--template", "webapp", "--note", "PostgreSQL案"},
		{"--command", "make test", "--note", "PostgreSQL案", "--template", "webapp"},
		{"--note", "PostgreSQL案", "--template", "webapp", "--command", "make test"},
		{"--note", "PostgreSQL案", "--command", "make test", "--template", "webapp"},
	}
	for _, optionArgs := range options {
		args := append([]string{"fork", "123"}, optionArgs...)
		cmd, err := ParseCommand(args)
		if err != nil {
			t.Fatalf("args %#v: %v", args, err)
		}
		if cmd.Template != "webapp" || cmd.Command != "make test" || cmd.Note == nil || *cmd.Note != "PostgreSQL案" {
			t.Fatalf("args %#v parsed as %#v", args, cmd)
		}
	}
}

func TestForkコマンドは重複不足未知OptionをUsageErrorにする(t *testing.T) {
	tests := [][]string{
		{"fork", "123", "--template", "webapp", "--note", "a", "--note", "b"},
		{"fork", "123", "--template", "webapp", "--note"},
		{"fork", "123", "--template", "webapp", "--label", "x"},
	}
	for _, args := range tests {
		_, err := ParseCommand(args)
		if err == nil || !strings.Contains(err.Error(), forkUsage) {
			t.Fatalf("args %#v error = %v", args, err)
		}
	}
}

func TestAnnotateコマンドを解析して不正Optionを拒否する(t *testing.T) {
	cmd, err := ParseCommand([]string{"annotate", "123", "--note", "API実装中"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Kind != CommandAnnotate || cmd.Cell != "123" || cmd.Note == nil || *cmd.Note != "API実装中" {
		t.Fatalf("command = %#v", cmd)
	}
	for _, args := range [][]string{
		{"annotate", "123", "--note"},
		{"annotate", "123", "--label", "x"},
		{"annotate", "123", "--note", "x", "--note", "y"},
	} {
		_, err := ParseCommand(args)
		if err == nil || !strings.Contains(err.Error(), annotateUsage) {
			t.Fatalf("args %#v error = %v", args, err)
		}
	}
}

func TestInitコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"init"})

	if err != nil {
		t.Fatalf("init解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandInit {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandInit)
	}
}

func TestLsコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"ls"})

	if err != nil {
		t.Fatalf("ls解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandList {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandList)
	}
}

func TestViewコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"view"})

	if err != nil {
		t.Fatalf("view解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandView {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandView)
	}
}

func TestHelpオプションを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"--help"})

	if err != nil {
		t.Fatalf("help解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandHelp {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandHelp)
	}
}

func TestVersionコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"version"})

	if err != nil {
		t.Fatalf("version解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandVersion {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandVersion)
	}
}

func TestVersionオプションを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"--version"})

	if err != nil {
		t.Fatalf("--version解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandVersion {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandVersion)
	}
}

func Test引数なしはViewコマンドとして解析する(t *testing.T) {
	cmd, err := ParseCommand([]string{})

	if err != nil {
		t.Fatalf("引数なし解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandRoot {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandRoot)
	}
}

func TestLsコマンドは余計な引数があるとエラーにする(t *testing.T) {
	_, err := ParseCommand([]string{"ls", "extra"})

	if err == nil {
		t.Fatal("lsに余計な引数があるのにエラーが返らなかった")
	}
	if err.Error() != "usage: paracell ls" {
		t.Fatalf("error = %q, want %q", err.Error(), "usage: paracell ls")
	}
}

func TestCleanコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"clean", "123", "--force"})

	if err != nil {
		t.Fatalf("clean解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandClean {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandClean)
	}
	if cmd.Cell != "123" {
		t.Fatalf("cell = %q, want %q", cmd.Cell, "123")
	}
	if !cmd.Force {
		t.Fatal("force = false, want true")
	}
}

func TestPendingコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"pending"})

	if err != nil {
		t.Fatalf("pending解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandPending {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandPending)
	}
}

func TestReadyコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"ready"})

	if err != nil {
		t.Fatalf("ready解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandReady {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandReady)
	}
}

func Test進み具合のコマンドを解析できる(t *testing.T) {
	for _, tc := range []struct {
		args []string
		kind CommandKind
		cell string
	}{
		{[]string{"review"}, CommandReview, ""},
		{[]string{"review", "--title", "T", "--body-file", "body.md"}, CommandReview, ""},
		{[]string{"implement"}, CommandImplement, ""},
		{[]string{"merge", "123"}, CommandMerge, "123"},
		{[]string{"merge", "123", "--squash"}, CommandMerge, "123"},
		{[]string{"merged", "123"}, CommandMerged, "123"},
		{[]string{"abandon", "123"}, CommandAbandon, "123"},
	} {
		cmd, err := ParseCommand(tc.args)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if cmd.Kind != tc.kind || cmd.Cell != tc.cell {
			t.Fatalf("%v: command = %#v", tc.args, cmd)
		}
	}
	for _, args := range [][]string{
		{"review", "123"}, {"review", "--title", "T"}, {"review", "--body-file", "b"}, {"review", "--title", "T", "--title", "U"},
		{"review", "--title", "", "--body-file", "b"}, {"review", "--other", "x"},
		{"implement", "123"}, {"merged"}, {"merged", ""}, {"merged", "1", "2"}, {"abandon"},
		{"merge"}, {"merge", ""}, {"merge", "1", "--fast"}, {"merge", "1", "--squash", "--rebase"},
	} {
		if _, err := ParseCommand(args); err == nil {
			t.Fatalf("%v returned no error", args)
		}
	}
}

func TestExitコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"exit"})

	if err != nil {
		t.Fatalf("exit解析でエラーが返った: %v", err)
	}
	if cmd.Kind != CommandExit {
		t.Fatalf("command kind = %q, want %q", cmd.Kind, CommandExit)
	}
}

func TestExitコマンドは余計な引数があるとエラーにする(t *testing.T) {
	_, err := ParseCommand([]string{"exit", "extra"})

	if err == nil {
		t.Fatal("exitに余計な引数があるのにエラーが返らなかった")
	}
	if err.Error() != "usage: paracell exit" {
		t.Fatalf("error = %q, want %q", err.Error(), "usage: paracell exit")
	}
}

func TestRunはHelpでUsageを出力する(t *testing.T) {
	dir := t.TempDir()

	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"--help"}, dir)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "usage: paracell [init|fork|queue|planned|dequeue|sync|annotate|ls|view|clean|pending|ready|review|implement|merge|merged|abandon|exit|version|help]\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRunはVersionを出力する(t *testing.T) {
	dir := t.TempDir()
	originalVersion := Version
	originalCommit := Commit
	originalDate := BuildDate
	defer func() {
		Version = originalVersion
		Commit = originalCommit
		BuildDate = originalDate
	}()
	Version = "v0.1.6"
	Commit = "abc1234"
	BuildDate = "2026-06-08T12:34:56Z"

	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"version"}, dir)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "paracell v0.1.6\ncommit: abc1234\nbuilt: 2026-06-08T12:34:56Z\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRunはVersionの開始Stdout完了をProjectログへ保存する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()

	_, err := captureStdout(func() error {
		return Run(context.Background(), []string{"version"}, dir)
	})
	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	data, err := readProjectLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	log := string(data)
	for _, want := range []string{
		"INFO  [paracell] command version started",
		"INFO  [paracell] stdout: paracell dev",
		"INFO  [paracell] stdout: commit: none",
		"INFO  [paracell] stdout: built: unknown",
		"INFO  [paracell] command version completed",
	} {
		if !strings.Contains(log, want) {
			t.Fatalf("log = %q, want %q", log, want)
		}
	}
}

func TestRunはCLI解析エラーもProjectログへ保存する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()

	err := Run(context.Background(), []string{"unsupported"}, dir)
	if err == nil {
		t.Fatal("unsupported commandでエラーが返らなかった")
	}
	data, readErr := readProjectLog(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.Contains(string(data), `ERROR [paracell] command parse failed: unsupported command "unsupported"`) {
		t.Fatalf("log = %q", data)
	}
}

func TestRunはLsでStateのCell一覧を出力する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	noted := appTestCell("cell-1", "123", "default")
	_ = noted.Group.SetNote("PostgreSQL案")
	if err := saveAppCells(store, noted, appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}

	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"ls"}, dir)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\nPostgreSQL案\tdefault\tready\tready\tin_progress\t-\t-\t-\n456\twebapp\tready\tready\tin_progress\t-\t-\t-\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRunはAnnotateでStateを更新しTmuxWorkspaceなしを成功扱いにする(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	config := []byte("project:\n  name: myapp\nproviders:\n  source: git\n  workspace: tmux\ntemplates: {}\n")
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), config, 0o644); err != nil {
		t.Fatal(err)
	}
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	tmuxPath := filepath.Join(binDir, "tmux")
	if err := os.WriteFile(tmuxPath, []byte("#!/bin/sh\necho \"can't find session\" >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := Run(context.Background(), []string{"annotate", "123", "--note", "  API\t実装\n中  "}, dir); err != nil {
		t.Fatalf("Run annotate returned error: %v", err)
	}
	cells, err := store.LoadCells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cells.Commanders) != 1 || cells.Groups[0].Note != "API 実装 中" {
		t.Fatalf("cells = %#v", cells)
	}
}

func TestRunはLsでStateがなくてもヘッダーだけ出力する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()

	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"ls"}, dir)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
	if _, err := os.Stat(filepath.Join(dir, ".paracell", "state.db")); err != nil {
		t.Fatalf("state.db was not initialized: %v", err)
	}
}

func TestRunはCellSource内からLsしてもProjectRootのStateを読む(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	cellSource := filepath.Join(dir, ".paracell", "cells", "123", "frontend")
	if err := os.MkdirAll(cellSource, 0o755); err != nil {
		t.Fatalf("cell sourceを作れなかった: %v", err)
	}

	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"ls"}, cellSource)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\n123\tdefault\tready\tready\tin_progress\t-\t-\t-\n456\twebapp\tready\tready\tin_progress\t-\t-\t-\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRunはPARACELLROOTがあればProject外からLsしてもProjectRootのStateを読む(t *testing.T) {
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	t.Setenv("PARACELL_ROOT", dir)

	other := t.TempDir()
	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"ls"}, other)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\n123\tdefault\tready\tready\tin_progress\t-\t-\t-\n456\twebapp\tready\tready\tin_progress\t-\t-\t-\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRunはLsでPdevYmlがなくても成功する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()

	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"ls"}, dir)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\n"
	if output != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
}

func TestRunはViewでCell一覧をTUIに渡す(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	original := runView
	defer func() { runView = original }()
	originalEnterCmd := runEnterCmd
	defer func() { runEnterCmd = originalEnterCmd }()
	originalClean := runClean
	defer func() { runClean = originalClean }()

	var got []query.CellView
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		_ = fork
		got = append([]query.CellView(nil), cells...)
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}
	runEnterCmd = func(ctx context.Context, cells usecase.CellPort, factory usecase.WorkspaceProviderFactory, cellName string) (*exec.Cmd, error) {
		t.Fatal("enterが呼ばれた")
		return nil, nil
	}
	runClean = func(ctx context.Context, cfg usecase.ConfigPort, source usecase.SourceProviderFactory, container usecase.ContainerProviderFactory, session usecase.WorkspaceProviderFactory, cells usecase.CellPort, cellName string, root string) error {
		t.Fatal("cleanが呼ばれた")
		return nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	want := []query.CellView{
		{Name: "123", Label: "123", Template: "default", Status: "ready", Progress: "in_progress", CreationStatus: "ready"},
		{Name: "456", Label: "456", Template: "webapp", Status: "ready", Progress: "in_progress", CreationStatus: "ready"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cells = %#v, want %#v", got, want)
	}
}

func TestRunはView開始前のParacellエラーもProjectログへ保存する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()

	err := Run(context.Background(), []string{"view"}, dir)
	if err == nil {
		t.Fatal("paracell.yamlがないのにエラーが返らなかった")
	}
	data, readErr := readProjectLog(dir)
	if readErr != nil {
		t.Fatalf("log was not saved: %v", readErr)
	}
	if !strings.Contains(string(data), "ERROR [paracell]") || !strings.Contains(string(data), err.Error()) {
		t.Fatalf("log = %q, error = %q", data, err)
	}
}

func TestRunはViewにTemplate一覧を渡す(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
  planning:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalView := runView
	defer func() { runView = originalView }()

	var gotTemplates []string
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = cells
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		_ = fork
		gotTemplates = append([]string(nil), templates...)
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if !reflect.DeepEqual(gotTemplates, []string{"default", "planning"}) {
		t.Fatalf("templates = %#v, want %#v", gotTemplates, []string{"default", "planning"})
	}
}

func TestRunはViewにCurrentCellを渡す(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PARACELL_CELL", "456")
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalView := runView
	defer func() { runView = originalView }()

	gotCurrentCell := ""
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = cells
		_ = templates
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		_ = fork
		gotCurrentCell = currentCell
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if gotCurrentCell != "456" {
		t.Fatalf("currentCell = %q, want %q", gotCurrentCell, "456")
	}
}

func TestRunはViewからForkHandlerを呼べる(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalView := runView
	defer func() { runView = originalView }()
	originalFork := runFork
	defer func() { runFork = originalFork }()

	var called bool
	runFork = func(ctx context.Context, cfg usecase.ConfigPort, source usecase.SourceProviderFactory, container usecase.ContainerProviderFactory, session usecase.WorkspaceProviderFactory, cells usecase.CellPort, issue string, templateName string, prefix string, command string, note *string, root string) (cell.CommanderCell, error) {
		_ = ctx
		_ = cfg
		_ = source
		_ = container
		_ = session
		_ = cells
		_ = note
		_ = root
		called = true
		if issue != "123" {
			t.Fatalf("issue = %q, want %q", issue, "123")
		}
		if templateName != "default" {
			t.Fatalf("template = %q, want %q", templateName, "default")
		}
		if command != "" {
			t.Fatalf("command = %q, want empty", command)
		}
		return appTestCell("cell-1", "123", "default").Commander, nil
	}
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = cells
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		cmd := fork("123", "default")
		if cmd == nil {
			t.Fatal("fork handlerがコマンドを返さなかった")
		}
		_ = cmd()
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if !called {
		t.Fatal("runForkが呼ばれなかった")
	}
}

func TestRunはViewからのForkでLoggingRunnerを使う(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalView := runView
	defer func() { runView = originalView }()
	originalFork := runFork
	defer func() { runFork = originalFork }()

	runFork = func(ctx context.Context, cfg usecase.ConfigPort, source usecase.SourceProviderFactory, container usecase.ContainerProviderFactory, session usecase.WorkspaceProviderFactory, cells usecase.CellPort, issue string, templateName string, prefix string, command string, note *string, root string) (cell.CommanderCell, error) {
		_ = ctx
		_ = cfg
		_ = cells
		_ = issue
		_ = templateName
		_ = command
		_ = note
		_ = root
		sourceFactory, ok := source.(provider.Factory)
		if !ok {
			t.Fatalf("source factory type = %T, want provider.Factory", source)
		}
		if _, ok := sourceFactory.Runner.(system.LoggingRunner); !ok {
			t.Fatalf("source runner type = %T, want system.LoggingRunner", sourceFactory.Runner)
		}
		containerFactory, ok := container.(provider.Factory)
		if !ok {
			t.Fatalf("container factory type = %T, want provider.Factory", container)
		}
		if _, ok := containerFactory.Runner.(system.LoggingRunner); !ok {
			t.Fatalf("container runner type = %T, want system.LoggingRunner", containerFactory.Runner)
		}
		sessionFactory, ok := session.(provider.Factory)
		if !ok {
			t.Fatalf("session factory type = %T, want provider.Factory", session)
		}
		if _, ok := sessionFactory.Runner.(system.LoggingRunner); !ok {
			t.Fatalf("session runner type = %T, want system.LoggingRunner", sessionFactory.Runner)
		}
		return appTestCell("cell-1", "123", "default").Commander, nil
	}
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = cells
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		cmd := fork("123", "default")
		if cmd == nil {
			t.Fatal("fork handlerがコマンドを返さなかった")
		}
		_ = cmd()
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
}

func TestRunは引数なしでRootWorkspaceEnterを実行する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates: {}
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalRoot := runEnterRoot
	defer func() { runEnterRoot = originalRoot }()
	originalView := runView
	defer func() { runView = originalView }()

	called := false
	var gotProject string
	runEnterRoot = func(ctx context.Context, cfg usecase.ConfigPort, factory usecase.WorkspaceProviderFactory) error {
		loaded, err := cfg.Load(ctx)
		if err != nil {
			return err
		}
		providerFactory, ok := factory.(provider.Factory)
		if !ok {
			t.Fatalf("factory type = %T, want provider.Factory", factory)
		}
		commandRunner, ok := providerFactory.Runner.(system.LoggingRunner)
		if !ok {
			t.Fatalf("runner type = %T, want system.LoggingRunner", providerFactory.Runner)
		}
		if commandRunner.Logger == nil || commandRunner.Stdin != os.Stdin || commandRunner.Stdout != os.Stdout || commandRunner.Stderr != os.Stderr {
			t.Fatalf("interactive logging runner is not fully connected: %#v", commandRunner)
		}
		called = true
		gotProject = loaded.ProjectName
		return nil
	}
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		_ = fork
		t.Fatal("viewが呼ばれた")
		return viewadapter.Result{}, nil
	}

	if err := Run(context.Background(), nil, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if !called {
		t.Fatal("root session enterが呼ばれなかった")
	}
	if gotProject != "myapp" {
		t.Fatalf("project = %q, want %q", gotProject, "myapp")
	}
}

func TestRunはExitでWorkspaceExitを実行する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates: {}
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalExit := runExit
	defer func() { runExit = originalExit }()

	called := false
	runExit = func(ctx context.Context, cfg usecase.ConfigPort, factory usecase.WorkspaceProviderFactory) error {
		loaded, err := cfg.Load(ctx)
		if err != nil {
			return err
		}
		if loaded.WorkspaceDriverType != template.Tmux {
			t.Fatalf("session provider = %q, want tmux", loaded.WorkspaceDriverType)
		}
		_ = factory
		called = true
		return nil
	}

	if err := Run(context.Background(), []string{"exit"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if !called {
		t.Fatal("session exitが呼ばれなかった")
	}
}

func TestRunはViewコマンドで引き続きTUIを起動する(t *testing.T) {
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := store.SaveCells(context.Background(), nil, nil); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalRoot := runEnterRoot
	defer func() { runEnterRoot = originalRoot }()
	originalView := runView
	defer func() { runView = originalView }()

	runEnterRoot = func(ctx context.Context, cfg usecase.ConfigPort, factory usecase.WorkspaceProviderFactory) error {
		t.Fatal("root enterが呼ばれた")
		return nil
	}
	called := false
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = cells
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = clean
		_ = markMerged
		_ = fork
		called = true
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if !called {
		t.Fatal("viewが呼ばれなかった")
	}
}

func TestRunはViewでEnterしたCellをEnter処理に渡す(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates: {}
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalView := runView
	defer func() { runView = originalView }()
	originalEnterCmd := runEnterCmd
	defer func() { runEnterCmd = originalEnterCmd }()
	originalClean := runClean
	defer func() { runClean = originalClean }()

	var entered string
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = templates
		_ = currentCell
		_ = reload
		_ = exit
		_ = clean
		_ = markMerged
		_ = fork
		cmd := enter(cells[0].Name)
		if cmd == nil {
			t.Fatal("enterでコマンドが返らなかった")
		}
		return viewadapter.Result{
			Action: viewadapter.ActionEnter,
			Cell:   cells[0].Name,
		}, nil
	}
	runEnterCmd = func(ctx context.Context, cells usecase.CellPort, factory usecase.WorkspaceProviderFactory, cellName string) (*exec.Cmd, error) {
		if _, ok := factory.(provider.Factory); !ok {
			t.Fatalf("factory type = %T, want provider.Factory", factory)
		}
		entered = cellName
		return exec.Command("true"), nil
	}
	runClean = func(ctx context.Context, cfg usecase.ConfigPort, source usecase.SourceProviderFactory, container usecase.ContainerProviderFactory, session usecase.WorkspaceProviderFactory, cells usecase.CellPort, cellName string, root string) error {
		t.Fatal("cleanが呼ばれた")
		return nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if entered != "123" {
		t.Fatalf("entered cell = %q, want %q", entered, "123")
	}
}

func TestRunはViewでddしたCellをClean処理に渡す(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates: {}
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalView := runView
	defer func() { runView = originalView }()
	originalClean := runClean
	defer func() { runClean = originalClean }()

	var deleted string
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = exit
		_ = markMerged
		_ = fork
		if err := clean(cells[0].Name); err != nil {
			t.Fatalf("cleanでエラーが返った: %v", err)
		}
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}
	runClean = func(ctx context.Context, cfg usecase.ConfigPort, source usecase.SourceProviderFactory, container usecase.ContainerProviderFactory, session usecase.WorkspaceProviderFactory, cells usecase.CellPort, cellName string, root string) error {
		_ = ctx
		_ = cfg
		_ = source
		_ = container
		_ = session
		_ = cells
		deleted = cellName
		return nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if deleted != "123" {
		t.Fatalf("deleted cell = %q, want %q", deleted, "123")
	}
}

func TestRunはViewのmerge済みと中止をCell名でStateに保存する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), []byte("project:\n  name: myapp\nproviders:\n  source: git\n  workspace: tmux\ntemplates: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	originalView := runView
	defer func() { runView = originalView }()

	var views []query.CellView
	var errs []error
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, exit func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		errs = append(errs, markMerged("456"), markAbandoned("123"))
		views, _ = reload()
		errs = append(errs, markMerged("456"), markAbandoned("456"), markMerged("123"))
		return viewadapter.Result{Action: viewadapter.ActionQuit}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if errs[0] != nil || errs[1] != nil || errs[2] == nil || errs[3] == nil || errs[4] == nil {
		t.Fatalf("errors = %v", errs)
	}
	if len(views) != 2 || views[0].Progress != "abandoned" || views[1].Progress != "merged" {
		t.Fatalf("views = %#v", views)
	}
}
func TestRunはViewのGoRoot選択でRootWorkspaceEnterを実行する(t *testing.T) {
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	originalRoot := runEnterRoot
	defer func() { runEnterRoot = originalRoot }()
	originalView := runView
	defer func() { runView = originalView }()

	goRootCalled := false
	runEnterRoot = func(ctx context.Context, cfg usecase.ConfigPort, factory usecase.WorkspaceProviderFactory) error {
		_ = ctx
		_ = cfg
		_ = factory
		goRootCalled = true
		return nil
	}
	runView = func(ctx context.Context, cells []query.CellView, templates []string, currentCell string, reload func() ([]query.CellView, error), reloadQueue func() ([]query.QueueView, error), enter func(string) tea.Cmd, goRoot func() error, clean func(string) error, markMerged func(string) error, markAbandoned func(string) error, fork func(issue string, template string) tea.Cmd) (viewadapter.Result, error) {
		_ = ctx
		_ = cells
		_ = templates
		_ = currentCell
		_ = reload
		_ = enter
		_ = clean
		_ = markMerged
		_ = fork
		if err := goRoot(); err != nil {
			t.Fatalf("goRootでエラーが返った: %v", err)
		}
		return viewadapter.Result{Action: viewadapter.ActionGoRoot}, nil
	}

	if err := Run(context.Background(), []string{"view"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if !goRootCalled {
		t.Fatal("root session enterが呼ばれなかった")
	}
}

func TestRunはCreateでProvidersがない設定をエラーにする(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	err := Run(context.Background(), []string{"fork", "123", "--template", "default"}, dir)

	if err == nil {
		t.Fatal("providersがないのにエラーが返らなかった")
	}
	if err.Error() != "providers.source is required" {
		t.Fatalf("error = %q, want %q", err.Error(), "providers.source is required")
	}
}

func TestRunはCreateでContainerProviderがなくてもDockerを実行しない(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
    targets:
      web:
        containers:
          web: {}
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}

	err := Run(context.Background(), []string{"fork", "123", "--template", "default"}, dir)

	if err == nil {
		t.Fatal("git/tmuxが実行できない環境なのにエラーが返らなかった")
	}
	if err.Error() == `exec: "docker": executable file not found in $PATH` {
		t.Fatalf("container provider未設定なのにdockerが実行された: %v", err)
	}
}

func TestRunはCleanでContainerProviderがなくてもDockerを実行しない(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "paracell.yaml")
	content := []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates: {}
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("設定を書けなかった: %v", err)
	}
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}

	err := Run(context.Background(), []string{"clean", "123"}, dir)

	if err == nil {
		t.Fatal("tmux/gitが実行できない環境なのにエラーが返らなかった")
	}
	if err.Error() == `exec: "docker": executable file not found in $PATH` {
		t.Fatalf("container provider未設定なのにdockerが実行された: %v", err)
	}
}

func TestRunはReadyでPARACELL_CELLのStatusを更新する(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PARACELL_CELL", "123")
	t.Setenv("PARACELL_ROOT", "")
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), []byte(`project:
  name: myapp
providers:
  source: git
  workspace: tmux
templates:
  default:
    commanderCell:
      name: workspace
      workspace:
        windows: []
`), 0o644); err != nil {
		t.Fatalf("config保存でエラーが返った: %v", err)
	}
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatalf("state保存でエラーが返った: %v", err)
	}

	if err := Run(context.Background(), []string{"ready"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}

	cells, err := store.LoadCells(context.Background())
	if err != nil {
		t.Fatalf("state読み込みでエラーが返った: %v", err)
	}
	if cells.Commanders[0].Status != cell.Ready {
		t.Fatalf("cell = %#v, want status %q", cells.Commanders[0], cell.Ready)
	}
}

func TestRunはPendingでPARACELL_CELLのStatusを更新する(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PARACELL_CELL", "456")
	t.Setenv("PARACELL_ROOT", "")
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatal(err)
	}

	if err := Run(context.Background(), []string{"pending"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}

	cells, err := store.LoadCells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cells.Commanders[0].Status != cell.Ready || cells.Commanders[1].Status != cell.Pending {
		t.Fatalf("cells = %#v", cells.Commanders)
	}
	t.Setenv("PARACELL_CELL", "missing")
	if err := Run(context.Background(), []string{"pending"}, dir); err == nil || !strings.Contains(err.Error(), `cell "missing" not found`) {
		t.Fatalf("error = %v", err)
	}
}

func TestRunはReviewとImplementでPARACELL_CELLの進み具合を更新する(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PARACELL_CELL", "456")
	t.Setenv("PARACELL_ROOT", "")
	// Without providers.review, review only marks the Cell in review.
	config := []byte("project:\n  name: myapp\nproviders:\n  source: git\n  workspace: tmux\ntemplates: {}\n")
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), config, 0o644); err != nil {
		t.Fatal(err)
	}
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatal(err)
	}
	progress := func() [2]cell.CellProgress {
		t.Helper()
		cells, err := store.LoadCells(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return [2]cell.CellProgress{cells.Commanders[0].Progress, cells.Commanders[1].Progress}
	}
	if err := Run(context.Background(), []string{"review"}, dir); err != nil {
		t.Fatal(err)
	}
	if got := progress(); got != [2]cell.CellProgress{cell.InProgress, cell.InReview} {
		t.Fatalf("after review = %v", got)
	}
	if err := Run(context.Background(), []string{"review"}, dir); err == nil {
		t.Fatal("review on an in-review cell returned no error")
	}
	if err := Run(context.Background(), []string{"implement"}, dir); err != nil {
		t.Fatal(err)
	}
	if got := progress(); got != [2]cell.CellProgress{cell.InProgress, cell.InProgress} {
		t.Fatalf("after implement = %v", got)
	}
	t.Setenv("PARACELL_CELL", "")
	for _, command := range []string{"review", "implement"} {
		if err := Run(context.Background(), []string{command}, dir); err == nil || err.Error() != "PARACELL_CELL is required" {
			t.Fatalf("%s outside a cell: error = %v", command, err)
		}
	}
}

func TestRunはMergedとAbandonをCellの外から名前で記録しclean可能にする(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PARACELL_CELL", "")
	t.Setenv("PARACELL_ROOT", "")
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default"), appTestCell("cell-2", "456", "webapp")); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), []string{"merged", "123"}, dir); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), []string{"abandon", "456"}, dir); err != nil {
		t.Fatal(err)
	}
	cells, err := store.LoadCells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cells.Commanders[0].Progress != cell.Merged || cells.Commanders[1].Progress != cell.Abandoned {
		t.Fatalf("cells = %#v", cells.Commanders)
	}
	for _, args := range [][]string{{"abandon", "123"}, {"merged", "456"}, {"merged", "missing"}} {
		if err := Run(context.Background(), args, dir); err == nil {
			t.Fatalf("%v returned no error", args)
		}
	}
	for _, commander := range cells.Commanders {
		if err := commander.EnsureCanBeCleaned(); err != nil {
			t.Fatalf("%s cannot be cleaned: %v", commander.ID, err)
		}
	}
}

func TestRunはPendingでPARACELL_CELLがないと失敗する(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PARACELL_CELL", "")

	err := Run(context.Background(), []string{"pending"}, dir)

	if err == nil {
		t.Fatal("PARACELL_CELLがないのにエラーが返らなかった")
	}
	if err.Error() != "PARACELL_CELL is required" {
		t.Fatalf("error = %q, want %q", err.Error(), "PARACELL_CELL is required")
	}
}

func TestCurrentCellはResurrect後の作業DirectoryからCell名を復元する(t *testing.T) {
	t.Setenv("PARACELL_CELL", "")
	t.Setenv("PARACELL_ROOT", "")
	root := t.TempDir()
	for _, workdir := range []string{
		filepath.Join(root, ".paracell", "cells", "123"),
		filepath.Join(root, ".paracell", "cells", "123", "internal"),
		filepath.Join(root, ".paracell", "cells", "123", "frontend", "src"),
	} {
		got, err := currentCell(workdir)
		if err != nil {
			t.Fatalf("currentCell(%q)でエラーが返った: %v", workdir, err)
		}
		if got != "123" {
			t.Fatalf("currentCell(%q) = %q, want %q", workdir, got, "123")
		}
		if got := projectRootForWorkdir(workdir); got != root {
			t.Fatalf("projectRootForWorkdir(%q) = %q, want %q", workdir, got, root)
		}
	}
	if _, err := currentCell(filepath.Join(root, ".paracell", "cells")); err == nil {
		t.Fatal("the cells directory was taken for a Cell")
	}
}

func TestRunはEnvがなくてもCellの作業DirectoryからPendingとReadyを記録する(t *testing.T) {
	t.Setenv("PARACELL_CELL", "")
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	if err := saveAppCells(store, appTestCell("cell-1", "123", "default")); err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(dir, ".paracell", "cells", "123", "internal")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"pending", "ready"} {
		if err := Run(context.Background(), []string{command}, workdir); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		cells, err := store.LoadCells(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got := cells.Commanders[0].Status; string(got) != command {
			t.Fatalf("%s: status = %q", command, got)
		}
	}
}

func TestInitは新しいProjectで設定とClaudeのHookを作り何も表示しない(t *testing.T) {
	dir := t.TempDir()

	out, err := captureStdout(func() error {
		return Run(context.Background(), []string{"init"}, dir)
	})

	if err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}
	if out != "" {
		t.Fatalf("stdout = %q, want empty", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "paracell.yaml")); err != nil {
		t.Fatalf("paracell.yamlが作られなかった: %v", err)
	}
	assertParacellHooks(t, filepath.Join(dir, ".claude", "settings.json"))
}

func TestInitは既存のParacellYamlを書き換えずにClaudeのHookを入れる(t *testing.T) {
	dir := t.TempDir()
	config := []byte("project: {name: myapp}\nproviders: {source: git, workspace: tmux}\ntemplates: {}\n")
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), config, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Run(context.Background(), []string{"init"}, dir); err != nil {
		t.Fatalf("Runでエラーが返った: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "paracell.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(config) {
		t.Fatalf("paracell.yaml = %q, want unchanged %q", got, config)
	}
	assertParacellHooks(t, filepath.Join(dir, ".claude", "settings.json"))
}

func TestInitは壊れたClaudeSettingsをエラーにして変えない(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := []byte(`{"hooks": `)
	if err := os.WriteFile(settings, broken, 0o644); err != nil {
		t.Fatal(err)
	}

	err := Run(context.Background(), []string{"init"}, dir)

	if err == nil {
		t.Fatal("壊れたsettings.jsonなのにエラーが返らなかった")
	}
	if !strings.Contains(err.Error(), settings) {
		t.Fatalf("error %q does not contain the path %q", err, settings)
	}
	got, readErr := os.ReadFile(settings)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != string(broken) {
		t.Fatalf("settings.json = %q, want unchanged %q", got, broken)
	}
}

func assertParacellHooks(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("settings.jsonが読めない: %v", err)
	}
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings.jsonがJSONとして読めない: %v", err)
	}
	want := map[string]string{
		"UserPromptSubmit": `[ -z "$PARACELL_CELL" ] || paracell pending`,
		"Stop":             `[ -z "$PARACELL_CELL" ] || paracell ready`,
	}
	for event, command := range want {
		entries := settings.Hooks[event]
		if len(entries) != 1 || len(entries[0].Hooks) != 1 || entries[0].Hooks[0].Type != "command" || entries[0].Hooks[0].Command != command {
			t.Fatalf("hooks.%s = %#v, want one command hook %q", event, entries, command)
		}
	}
}

func captureStdout(fn func() error) (string, error) {
	original := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		return "", err
	}
	os.Stdout = write
	defer func() {
		os.Stdout = original
	}()

	runErr := fn()
	closeErr := write.Close()
	output, readErr := io.ReadAll(read)
	if closeErr != nil && runErr == nil {
		runErr = closeErr
	}
	if readErr != nil && runErr == nil {
		runErr = readErr
	}
	return string(output), runErr
}

func readProjectLog(dir string) ([]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, ".paracell", "logs", "paracell-*.log"))
	if err != nil {
		return nil, err
	}
	if len(paths) != 1 {
		return nil, fmt.Errorf("daily log files = %v, want one file", paths)
	}
	return os.ReadFile(paths[0])
}

func Test未対応コマンドはエラーにする(t *testing.T) {
	_, err := ParseCommand([]string{"list"})

	if err == nil {
		t.Fatal("未対応コマンドなのにエラーが返らなかった")
	}
}

type fakeRunner struct {
	calls   []string
	outputs map[string]string
}

func (r *fakeRunner) Run(ctx context.Context, name string, args ...string) error {
	_ = ctx
	r.calls = append(r.calls, name+" "+joinArgs(args))
	return nil
}

func (r *fakeRunner) Output(ctx context.Context, name string, args ...string) (string, error) {
	_ = ctx
	return r.outputs[name+" "+joinArgs(args)], nil
}

func joinArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	out := args[0]
	for _, arg := range args[1:] {
		out += " " + arg
	}
	return out
}

func TestParseCommandはReviewのTitleとBodyFileとMergeの方法を読む(t *testing.T) {
	cmd, err := ParseCommand([]string{"review", "--body-file", "body.md", "--title", "feat: x"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Title == nil || *cmd.Title != "feat: x" || cmd.BodyFile == nil || *cmd.BodyFile != "body.md" {
		t.Fatalf("command = %#v", cmd)
	}
	for args, want := range map[string]usecase.MergeMethod{"": "", "--squash": usecase.MergeSquash, "--rebase": usecase.MergeRebase} {
		input := []string{"merge", "123"}
		if args != "" {
			input = append(input, args)
		}
		cmd, err := ParseCommand(input)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.MergeMethod != want {
			t.Fatalf("%v: method = %q, want %q", input, cmd.MergeMethod, want)
		}
	}
}
