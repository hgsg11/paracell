package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/adapter/state"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

type enterProject struct {
	dir     string
	tmuxLog string
}

func newEnterProject(t *testing.T) enterProject {
	t.Helper()
	t.Setenv("PARACELL_ROOT", "")
	t.Setenv("PARACELL_CELL", "")
	dir := t.TempDir()
	bin := t.TempDir()
	tmuxLog := filepath.Join(t.TempDir(), "tmux.log")
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\necho \"$@\" >> '"+tmuxLog+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Chdir(dir)
	return enterProject{dir: dir, tmuxLog: tmuxLog}
}

func (p enterProject) startTicket(t *testing.T, issue string, workspaceDriver string) string {
	t.Helper()
	store := state.NewSQLiteCellAdapter(filepath.Join(p.dir, ".paracell", "state.db"))
	if err := store.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		started, err := ticket.NewDevelopmentTicket("ticket-"+issue, issue, "title of "+issue)
		if err != nil {
			return set, err
		}
		group, err := cell.NewCellGroup("group-"+issue, issue, "myapp", "default", "git", "none", "none", started.ID)
		if err != nil {
			return set, err
		}
		workspace, err := cell.NewWorkspace(workspaceDriver, nil)
		if err != nil {
			return set, err
		}
		commander, err := cell.NewCommanderCell("cell-"+issue, group.ID(), workspace)
		if err != nil {
			return set, err
		}
		source, err := cell.NewSource(".", "main", "feat/"+issue)
		if err != nil {
			return set, err
		}
		target, err := cell.NewTargetCell("target-"+issue, group.ID(), "repository", &source, nil)
		if err != nil {
			return set, err
		}
		set.Tickets = append(set.Tickets, started)
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		set.Targets = append(set.Targets, target)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	cellDir := filepath.Join(p.dir, ".paracell", "cells", issue)
	if err := os.MkdirAll(cellDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return cellDir
}

func (p enterProject) queueTicket(t *testing.T, issue string) {
	t.Helper()
	store := state.NewSQLiteCellAdapter(filepath.Join(p.dir, ".paracell", "state.db"))
	if err := store.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		waiting, err := ticket.NewDevelopmentTicket("ticket-"+issue, issue, "title of "+issue)
		if err != nil {
			return set, err
		}
		set.Tickets = append(set.Tickets, waiting)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (p enterProject) assertTmuxUntouched(t *testing.T) {
	t.Helper()
	if calls, err := os.ReadFile(p.tmuxLog); err == nil {
		t.Fatalf("tmux calls = %q, want none", calls)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

type enterResult struct {
	exitCode int
	stdout   string
	stderr   string
}

func runEnter(t *testing.T, args ...string) enterResult {
	t.Helper()
	var result enterResult
	stderr, err := captureOutput(&os.Stderr, func() error {
		stdout, err := captureStdout(func() error {
			result.exitCode = Run(context.Background(), append([]string{"enter"}, args...))
			return nil
		})
		result.stdout = stdout
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	result.stderr = stderr
	return result
}

func resolvedPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(strings.TrimSpace(path))
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestParseCommand_AC1_Enterはissueと区切りの後のコマンドと引数を読む(t *testing.T) {
	cmd, err := ParseCommand([]string{"enter", "237", "--", "claude", "-p", "--", "x"})

	if err != nil {
		t.Fatal(err)
	}
	want := Command{Kind: CommandEnter, Issue: "237", CellArgs: []string{"claude", "-p", "--", "x"}}
	if !reflect.DeepEqual(cmd, want) {
		t.Fatalf("cmd = %#v, want %#v", cmd, want)
	}
}

func TestParseCommand_AC6_Enterは区切りかコマンドのない呼び出しを使い方のエラーにする(t *testing.T) {
	for _, args := range [][]string{
		{"enter"},
		{"enter", "237"},
		{"enter", "237", "--"},
		{"enter", "237", "pwd"},
		{"enter", "237", "--", ""},
		{"enter", "", "--", "pwd"},
		{"enter", "--", "pwd"},
	} {
		if _, err := ParseCommand(args); err == nil || err.Error() != enterUsage {
			t.Fatalf("ParseCommand(%q) error = %v, want %q", args, err, enterUsage)
		}
	}
}

func TestRunEnter_AC1_AC7_headlessのCellの作業ディレクトリでコマンドを動かしtmuxに触らない(t *testing.T) {
	project := newEnterProject(t)
	cellDir := project.startTicket(t, "1", "headless")

	result := runEnter(t, "1", "--", "pwd")

	if result.exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q", result.exitCode, result.stderr)
	}
	if got, want := resolvedPath(t, result.stdout), resolvedPath(t, cellDir); got != want {
		t.Fatalf("pwd = %q, want %q", got, want)
	}
	project.assertTmuxUntouched(t)
}

func TestRunEnter_AC1_AC7_tmuxのCellの作業ディレクトリでコマンドを動かしsessionとwindowを変えない(t *testing.T) {
	project := newEnterProject(t)
	cellDir := project.startTicket(t, "1", "tmux")

	result := runEnter(t, "1", "--", "pwd")

	if result.exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q", result.exitCode, result.stderr)
	}
	if got, want := resolvedPath(t, result.stdout), resolvedPath(t, cellDir); got != want {
		t.Fatalf("pwd = %q, want %q", got, want)
	}
	project.assertTmuxUntouched(t)
}

func TestRunEnter_AC2_コマンドの環境にPARACELL_CELLとPARACELL_ROOTがある(t *testing.T) {
	project := newEnterProject(t)
	project.startTicket(t, "1", "headless")

	result := runEnter(t, "1", "--", "sh", "-c", `printf '%s\n%s\n' "$PARACELL_CELL" "$PARACELL_ROOT"`)

	lines := strings.Split(strings.TrimSpace(result.stdout), "\n")
	if result.exitCode != 0 || len(lines) != 2 {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q", result.exitCode, result.stdout, result.stderr)
	}
	if lines[0] != "1" || resolvedPath(t, lines[1]) != resolvedPath(t, project.dir) {
		t.Fatalf("PARACELL_CELL = %q, PARACELL_ROOT = %q, want 1 and %q", lines[0], lines[1], project.dir)
	}
}

func TestRunEnter_AC3_コマンドの標準入力と標準出力と標準エラーをそのままつなぐ(t *testing.T) {
	project := newEnterProject(t)
	project.startTicket(t, "1", "headless")
	input := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(input, []byte("from stdin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	original := os.Stdin
	os.Stdin = stdin
	defer func() { os.Stdin = original }()

	result := runEnter(t, "1", "--", "sh", "-c", "cat; echo to stderr >&2")

	if result.exitCode != 0 || result.stdout != "from stdin\n" || result.stderr != "to stderr\n" {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q", result.exitCode, result.stdout, result.stderr)
	}
}

func TestRunEnter_AC4_終了コードをコマンドの終了コードにする(t *testing.T) {
	project := newEnterProject(t)
	project.startTicket(t, "1", "headless")

	succeeded := runEnter(t, "1", "--", "true")
	failed := runEnter(t, "1", "--", "sh", "-c", "exit 3")
	failedWithOne := runEnter(t, "1", "--", "false")

	if succeeded.exitCode != 0 || failed.exitCode != 3 || failedWithOne.exitCode != 1 {
		t.Fatalf("exit codes = %d, %d, %d, want 0, 3, 1", succeeded.exitCode, failed.exitCode, failedWithOne.exitCode)
	}
	if failed.stderr != "" || failedWithOne.stderr != "" {
		t.Fatalf("stderr = %q, %q, want none from paracell", failed.stderr, failedWithOne.stderr)
	}
}

func TestRunEnter_AC4_始まったコマンドの後のparacellのエラーは標準エラーに書き終了コードをコマンドのものにする(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	project := newEnterProject(t)
	project.startTicket(t, "1", "headless")
	logDir := filepath.Join(project.dir, ".paracell", "logs")
	t.Cleanup(func() {
		_ = os.Chmod(logDir, 0o755)
		logs, _ := filepath.Glob(filepath.Join(logDir, "*"))
		for _, log := range logs {
			_ = os.Chmod(log, 0o644)
		}
	})

	result := runEnter(t, "1", "--", "sh", "-c", `chmod 0 "$PARACELL_ROOT"/.paracell/logs/*; chmod 0500 "$PARACELL_ROOT/.paracell/logs"; exit 3`)

	if result.exitCode != 3 {
		t.Fatalf("exit code = %d, want 3, stderr = %q", result.exitCode, result.stderr)
	}
	if !strings.Contains(result.stderr, "open log file") {
		t.Fatalf("stderr = %q, want %q", result.stderr, "open log file")
	}
}

func TestRunEnter_AC6_paracellの失敗はコマンドを動かさず理由を標準エラーに書き125で終わる(t *testing.T) {
	project := newEnterProject(t)
	project.startTicket(t, "1", "headless")
	project.queueTicket(t, "2")
	marker := filepath.Join(t.TempDir(), "ran")
	cases := map[string]struct {
		args   []string
		reason string
	}{
		"登録のないチケット":   {args: []string{"9", "--", "touch", marker}, reason: "issue 9 is not queued"},
		"開始していないチケット": {args: []string{"2", "--", "touch", marker}, reason: "issue 2 is not started"},
		"区切りがない":      {args: []string{"1", "touch", marker}, reason: enterUsage},
		"コマンドがない":     {args: []string{"1", "--"}, reason: enterUsage},
		"issueもない":    {args: nil, reason: enterUsage},
		"コマンドを起動できない": {args: []string{"1", "--", "paracell-command-that-does-not-exist"}, reason: "run command in cell 1"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			result := runEnter(t, c.args...)

			if result.exitCode != enterFailureExitCode {
				t.Fatalf("exit code = %d, want %d", result.exitCode, enterFailureExitCode)
			}
			if !strings.Contains(result.stderr, c.reason) {
				t.Fatalf("stderr = %q, want %q", result.stderr, c.reason)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("command ran: stat error = %v", err)
			}
		})
	}
}

func TestRunEnter_AC6_作成に失敗したCellではコマンドを動かさず125で終わる(t *testing.T) {
	project := newEnterProject(t)
	project.startTicket(t, "1", "headless")
	store := state.NewSQLiteCellAdapter(filepath.Join(project.dir, ".paracell", "state.db"))
	if err := store.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Groups[0].FailCreation(cell.CreationStageSource, os.ErrPermission)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")

	result := runEnter(t, "1", "--", "touch", marker)

	if result.exitCode != enterFailureExitCode || !strings.Contains(result.stderr, "creation is failed") {
		t.Fatalf("exit code = %d, stderr = %q", result.exitCode, result.stderr)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("command ran: stat error = %v", err)
	}
}

func TestRun_AC6_enter以外のコマンドの失敗は今までどおり終了コード1にする(t *testing.T) {
	newEnterProject(t)

	var code int
	_, err := captureOutput(&os.Stderr, func() error {
		code = Run(context.Background(), []string{"start", "9"})
		return nil
	})

	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
}

func TestREADME_AC9_コマンド一覧と使い方にenterがある(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}

	content := string(readme)

	for _, want := range []string{"\nparacell enter <issue> -- <command> [args...]\n", "\n- `enter`: ", "\n#### `paracell enter <issue> -- <command>`\n"} {
		if !strings.Contains(content, want) {
			t.Errorf("README does not contain %q", want)
		}
	}
}
