package usecase

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type statusTestPorts struct {
	*fakePorts
}

func newStatusTestPorts(t *testing.T) statusTestPorts {
	t.Helper()
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
	return statusTestPorts{fakePorts: ports}
}

func (p statusTestPorts) UpdateCells(ctx context.Context, update func(CellSet) (CellSet, error)) error {
	if err := p.fakePorts.UpdateCells(ctx, update); err != nil {
		return err
	}
	p.calls = append(p.calls, "save")
	return nil
}

func (p statusTestPorts) Notification(driver string) (Notifier, error) {
	if driver != "none" && driver != "tmux" && driver != "terminal-notifier" {
		return nil, fmt.Errorf("unsupported notification driver %q", driver)
	}
	p.calls = append(p.calls, "factory:notification:"+driver)
	return p, nil
}

func (p statusTestPorts) NotifyReady(_ context.Context, resource cell.WorkspaceResource, message string) error {
	p.calls = append(p.calls, "notify:"+resource.Name()+":"+message)
	p.workspaceResource = resource
	return nil
}

func TestMarkCellReadyはReadyにして通知する(t *testing.T) {
	ports := newStatusTestPorts(t)
	ports.cells.Commanders[0].MarkPending()
	commander, err := (MarkCellReadyUseCase{Cells: ports, NotificationFactory: ports}).Execute(context.Background(), MarkCellReadyInput{Cell: "123"})
	if err != nil {
		t.Fatalf("MarkCellReadyでエラーが返った: %v", err)
	}
	if commander.Status() != cell.Ready || ports.cells.Commanders[0].Status() != cell.Ready || ports.cells.Commanders[0].Version() != 2 {
		t.Fatalf("cell = %#v, stored = %#v", commander, ports.cells.Commanders[0])
	}
	want := []string{"save", "factory:notification:none", "notify:myapp-123:Ready: 123"}
	if !reflect.DeepEqual(ports.calls, want) {
		t.Fatalf("calls = %#v, want %#v", ports.calls, want)
	}
}

func TestMarkCellReadyはReadyのCellでも成功し通知する(t *testing.T) {
	ports := newStatusTestPorts(t)
	if _, err := (MarkCellReadyUseCase{Cells: ports, NotificationFactory: ports}).Execute(context.Background(), MarkCellReadyInput{Cell: "group-cell-1"}); err != nil {
		t.Fatal(err)
	}
	if ports.cells.Commanders[0].Status() != cell.Ready || ports.cells.Commanders[0].Version() != 1 {
		t.Fatalf("stored = %#v", ports.cells.Commanders[0])
	}
	want := []string{"save", "factory:notification:none", "notify:myapp-123:Ready: 123"}
	if !reflect.DeepEqual(ports.calls, want) {
		t.Fatalf("calls = %#v, want %#v", ports.calls, want)
	}
}

func TestMarkCellPendingはPendingにして通知しない(t *testing.T) {
	ports := newStatusTestPorts(t)
	commander, err := (MarkCellPendingUseCase{Cells: ports}).Execute(context.Background(), MarkCellPendingInput{Cell: "123"})
	if err != nil {
		t.Fatalf("MarkCellPendingでエラーが返った: %v", err)
	}
	if commander.Status() != cell.Pending || ports.cells.Commanders[0].Status() != cell.Pending {
		t.Fatalf("cell = %#v", commander)
	}
	if _, err := (MarkCellPendingUseCase{Cells: ports}).Execute(context.Background(), MarkCellPendingInput{Cell: "123"}); err != nil {
		t.Fatalf("pending again returned %v", err)
	}
	if want := []string{"save", "save"}; !reflect.DeepEqual(ports.calls, want) {
		t.Fatalf("calls = %#v, want %#v", ports.calls, want)
	}
}

func TestMarkCellPendingとReadyは見つからないCellを保存も通知もしない(t *testing.T) {
	ports := newStatusTestPorts(t)
	_, pendingErr := (MarkCellPendingUseCase{Cells: ports}).Execute(context.Background(), MarkCellPendingInput{Cell: "missing"})
	_, readyErr := (MarkCellReadyUseCase{Cells: ports, NotificationFactory: ports}).Execute(context.Background(), MarkCellReadyInput{Cell: "cell-1"})
	for _, err := range []error{pendingErr, readyErr} {
		if err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("error = %v", err)
		}
	}
	if len(ports.calls) != 0 || ports.cells.Commanders[0].Version() != 1 {
		t.Fatalf("calls = %#v, stored = %#v", ports.calls, ports.cells.Commanders[0])
	}
}

func TestMarkCellReadyはsourceを持つTargetがあるCellのディレクトリのリソースで通知する(t *testing.T) {
	ports := newStatusTestPorts(t)
	addUsecaseSourceTarget(t, &ports.cells, "group-cell-1")

	_, err := (MarkCellReadyUseCase{Cells: ports, NotificationFactory: ports}).Execute(context.Background(), MarkCellReadyInput{Cell: "123"})

	if err != nil {
		t.Fatal(err)
	}
	if got := ports.workspaceResource.WorkingDirectory(); got != ".paracell/cells/123" {
		t.Fatalf("WorkingDirectory = %q, want .paracell/cells/123", got)
	}
}

func TestMarkCellReady_AC4_未知のnotification_driver名を持つCellをCell名とdriverが分かるエラーにし通知しない(t *testing.T) {
	ports := newStatusTestPorts(t)
	group, err := cell.CellGroupFactory{}.Restore("group-cell-1", "ticket-cell-1", "123", "myapp", "feat", "git", "none", "mail", "ready", "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	ports.cells.Groups[0] = group

	_, err = (MarkCellReadyUseCase{Cells: ports, NotificationFactory: ports}).Execute(context.Background(), MarkCellReadyInput{Cell: "123"})

	if err == nil || !strings.Contains(err.Error(), `cell 123: unsupported notification driver "mail"`) {
		t.Fatalf("error = %v", err)
	}
	for _, call := range ports.calls {
		if strings.HasPrefix(call, "notify:") {
			t.Fatalf("calls = %#v", ports.calls)
		}
	}
}
