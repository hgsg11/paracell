package cell

import (
	"testing"

	"github.com/hgsg11/paracell/internal/domain/template"
)

func newTestCommanderCell(t *testing.T) CommanderCell {
	t.Helper()
	window, err := NewWorkspaceWindow("agent", "codex")
	if err != nil {
		t.Fatal(err)
	}
	cell, err := NewCommanderCell("commander", "group", NewWorkspace(template.Tmux, []WorkspaceWindow{window}))
	if err != nil {
		t.Fatal(err)
	}
	return cell
}

func TestNewCommanderCellはReadyかつ版なしで作る(t *testing.T) {
	cell := newTestCommanderCell(t)
	if cell.ID != "commander" || cell.CellGroupID != "group" || cell.Status != Ready || cell.Version != 0 {
		t.Fatalf("cell = %#v", cell)
	}
	if cell.Workspace.Driver != template.Tmux || len(cell.Workspace.Windows) != 1 || cell.Workspace.Windows[0].Command != "codex" {
		t.Fatalf("workspace = %#v", cell.Workspace)
	}
}

func TestNewCommanderCellはIDとCellGroup参照を必須にする(t *testing.T) {
	for _, input := range [][2]string{{"", "group"}, {"commander", ""}, {"", ""}} {
		if _, err := NewCommanderCell(input[0], input[1], NewWorkspace(template.Tmux, nil)); err == nil {
			t.Fatalf("NewCommanderCell(%q, %q) returned no error", input[0], input[1])
		}
	}
}

func TestNewCommanderCellは渡されたWindowsを共有しない(t *testing.T) {
	windows := []WorkspaceWindow{{Name: "agent", Command: "codex"}}
	cell, err := NewCommanderCell("commander", "group", NewWorkspace(template.Tmux, windows))
	if err != nil {
		t.Fatal(err)
	}
	windows[0].Command = "changed"
	if cell.Workspace.Windows[0].Command != "codex" {
		t.Fatalf("windows were shared: %#v", cell.Workspace.Windows)
	}
}

func TestMarkPendingとMarkReadyは同じ状態でも成功する(t *testing.T) {
	cell := newTestCommanderCell(t)
	cell.MarkReady()
	if cell.Status != Ready {
		t.Fatalf("status = %q", cell.Status)
	}
	cell.MarkPending()
	cell.MarkPending()
	if cell.Status != Pending {
		t.Fatalf("status = %q", cell.Status)
	}
	cell.MarkReady()
	if cell.Status != Ready {
		t.Fatalf("status = %q", cell.Status)
	}
}
