package cell

import "testing"

func TestNewCommanderCellはReadyかつ版0で作る(t *testing.T) {
	commander := newTestCommander(t, "commander", "group", newTestWindow(t, "agent", "codex"))

	if commander.ID() != "commander" || commander.CellGroupID() != "group" || commander.Status() != Ready || commander.Version() != 0 {
		t.Fatalf("commander = %#v", commander)
	}
	workspace := commander.Workspace()
	if workspace.Driver() != "tmux" || len(workspace.Windows()) != 1 || workspace.Windows()[0].Command() != "codex" {
		t.Fatalf("workspace = %#v", workspace)
	}
}

func TestNewCommanderCellはIDとCellGroup参照を必須にする(t *testing.T) {
	workspace := newTestWorkspace(t)
	for _, input := range [][2]string{{"", "group"}, {"commander", ""}, {"", ""}} {
		if _, err := NewCommanderCell(input[0], input[1], workspace); err == nil {
			t.Fatalf("NewCommanderCell(%q, %q) returned no error", input[0], input[1])
		}
	}
}

func TestNewWorkspaceはdriver名を必須にし渡されたWindowsを共有しない(t *testing.T) {
	windows := []WorkspaceWindow{newTestWindow(t, "agent", "codex")}
	workspace, err := NewWorkspace("tmux", windows)
	if err != nil {
		t.Fatal(err)
	}

	windows[0] = newTestWindow(t, "changed", "changed")

	if workspace.Windows()[0].Name() != "agent" {
		t.Fatalf("windows were shared: %#v", workspace.Windows())
	}
	if _, err := NewWorkspace("", nil); err == nil {
		t.Fatal("empty workspace driver accepted")
	}
}

func TestNewWorkspaceWindowは名前を必須にする(t *testing.T) {
	if _, err := NewWorkspaceWindow("", "codex"); err == nil {
		t.Fatal("empty window name accepted")
	}
}

func TestMarkPendingとMarkReadyは同じ状態でも成功する(t *testing.T) {
	commander := newTestCommander(t, "commander", "group")
	commander.MarkReady()
	if commander.Status() != Ready {
		t.Fatalf("status = %q", commander.Status())
	}
	commander.MarkPending()
	commander.MarkPending()
	if commander.Status() != Pending {
		t.Fatalf("status = %q", commander.Status())
	}
	commander.MarkReady()
	if commander.Status() != Ready {
		t.Fatalf("status = %q", commander.Status())
	}
}
