package usecase

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

func TestEnterCellはCell名からsourceを持つTargetのあるCellのディレクトリのWorkspaceへ入るコマンドを返す(t *testing.T) {
	ctx := context.Background()
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	addUsecaseSourceTarget(t, &ports.cells, "group-cell-1")

	cmd, err := (EnterCellUseCase{Cells: ports, WorkspaceFactory: ports}).Execute(ctx, EnterCellInput{Cell: "123"})
	if err != nil {
		t.Fatalf("EnterCellでエラーが返った: %v", err)
	}
	if cmd == nil || !reflect.DeepEqual(cmd.Args, []string{"tmux", "switch-client", "-t", "myapp-123"}) {
		t.Fatalf("cmd = %#v", cmd)
	}
	wantCalls := []string{"factory:workspace:tmux", "workspace:enter-command:123"}
	if !reflect.DeepEqual(ports.calls, wantCalls) {
		t.Fatalf("呼び出し順 = %#v, want %#v", ports.calls, wantCalls)
	}
	if ports.workspaceResource.DisplayLabel() != "123" || ports.workspaceResource.WorkingDirectory() != ".paracell/cells/123" {
		t.Fatalf("resource = %#v", ports.workspaceResource)
	}
}

func TestEnterCellはsourceを持つTargetのないCellではプロジェクトのルートのWorkspaceへ入るコマンドを返す(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})

	_, err := (EnterCellUseCase{Cells: ports, WorkspaceFactory: ports}).Execute(context.Background(), EnterCellInput{Cell: "123"})

	if err != nil {
		t.Fatal(err)
	}
	if got := ports.workspaceResource.WorkingDirectory(); got != "." {
		t.Fatalf("WorkingDirectory = %q, want .", got)
	}
}

func TestEnterCellはtmux以外のWorkspaceドライバを拒否する(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	workspace, err := cell.NewWorkspace("screen", nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.cells.Commanders[0], err = cell.CommanderCellFactory{}.Restore("cell-1", "group-cell-1", workspace, "ready", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (EnterCellUseCase{Cells: ports, WorkspaceFactory: ports}).Execute(context.Background(), EnterCellInput{Cell: "123"})
	if err == nil || !strings.Contains(err.Error(), `cell 123: unsupported session driver "screen"`) {
		t.Fatalf("error = %v", err)
	}
	if len(ports.calls) != 0 {
		t.Fatalf("calls = %#v", ports.calls)
	}
}

func TestEnterCellは見つからないCellを伝える(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	for _, identifier := range []string{"missing", "cell-1"} {
		if _, err := (EnterCellUseCase{Cells: ports, WorkspaceFactory: ports}).Execute(context.Background(), EnterCellInput{Cell: identifier}); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("Enter(%q) error = %v", identifier, err)
		}
	}
	if len(ports.calls) != 0 {
		t.Fatalf("calls = %#v", ports.calls)
	}
}
