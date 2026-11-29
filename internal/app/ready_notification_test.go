package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/state"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/template"
)

// prepareNotifierProject writes a project that notifies through a fake
// terminal-notifier and stores one Cell "123". It returns the file the fake
// notifier appends its calls to.
func prepareNotifierProject(t *testing.T, dir string, notifierExitCode int, installNotifier bool) (string, state.SQLiteCellAdapter, cell.CellGroup) {
	t.Helper()
	t.Setenv("PARACELL_CELL", "123")
	t.Setenv("PARACELL_ROOT", "")
	t.Setenv("PATH", dir)
	calls := filepath.Join(dir, "calls")
	t.Setenv("NOTIFICATION_CALLS", calls)
	if installNotifier {
		script := "#!/bin/sh\nprintf '%s\\n' call \"$@\" >> \"$NOTIFICATION_CALLS\"\n"
		if notifierExitCode != 0 {
			script += "exit 1\n"
		}
		if err := os.WriteFile(filepath.Join(dir, "terminal-notifier"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	config := "project: {name: myapp}\nproviders: {source: git, workspace: tmux, notifications: terminal-notifier}\ntemplates: {}\n"
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	group, err := cell.NewCellGroup("group-cell-1", "123", "myapp", "default", template.Git, template.None, template.TerminalNotifierNotification, "")
	if err != nil {
		t.Fatal(err)
	}
	commander, err := cell.NewCommanderCell("cell-1", group.ID, cell.NewWorkspace(template.Tmux, nil))
	if err != nil {
		t.Fatal(err)
	}
	// Shell metacharacters must remain part of the single message argument.
	if err := group.SetNote("done; $(echo unsafe)"); err != nil {
		t.Fatal(err)
	}
	store := state.NewSQLiteCellAdapter(filepath.Join(dir, ".paracell", "state.db"))
	if err := store.SaveCells(context.Background(), []cell.CellGroup{group}, []cell.CommanderCell{commander}); err != nil {
		t.Fatal(err)
	}
	return calls, store, group
}

func TestReadyTerminalNotifier(t *testing.T) {
	for _, result := range []string{"success", "execution-error", "missing-executable"} {
		t.Run(result, func(t *testing.T) {
			dir := t.TempDir()
			exitCode := 0
			if result == "execution-error" {
				exitCode = 1
			}
			calls, _, group := prepareNotifierProject(t, dir, exitCode, result != "missing-executable")
			err := Run(context.Background(), []string{"ready"}, dir)
			if result == "success" && err != nil {
				t.Fatal(err)
			}
			if result == "execution-error" {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
					t.Fatalf("expected exit status 1, got %v", err)
				}
			}
			if result == "missing-executable" && !errors.Is(err, exec.ErrNotFound) {
				t.Fatalf("expected executable not found, got %v", err)
			}
			if result != "missing-executable" {
				got, err := os.ReadFile(calls)
				if err != nil {
					t.Fatal(err)
				}
				want := "call\n-message\nReady: " + group.Name().Value + "\n"
				if string(got) != want {
					t.Fatalf("calls = %q, want %q", got, want)
				}
			}
		})
	}
}

func TestPendingは通知しない(t *testing.T) {
	dir := t.TempDir()
	calls, store, _ := prepareNotifierProject(t, dir, 0, true)
	if err := Run(context.Background(), []string{"pending"}, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(calls); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pending notified: %v", err)
	}
	cells, err := store.LoadCells(context.Background())
	if err != nil || cells.Commanders[0].Status != cell.Pending {
		t.Fatalf("cells = %#v, %v", cells, err)
	}
}
