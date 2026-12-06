package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func pathsOf(t *testing.T, values []string) []plan.WorkspacePath {
	t.Helper()
	var paths []plan.WorkspacePath
	for _, value := range values {
		path, err := plan.NewWorkspacePath(value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func planTicket(t *testing.T, set *CellSet, ticketID string, modify []string, create []string) {
	t.Helper()
	item, err := plan.NewPlan(ticketID, modify, create)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := set.Plans.Add(item, plan.NewExistingPaths(pathsOf(t, modify))); err != nil {
		t.Fatal(err)
	}
}

func addWaitingTicket(t *testing.T, set *CellSet, ticketID string, issue string, modify []string, create []string) {
	t.Helper()
	waiting, err := ticket.DevelopmentTicketFactory{}.Restore(ticketID, issue, "title of "+issue, 1)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := queue.QueueEntryFactory{}.Restore("entry-"+issue, ticketID, "feat", "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	set.Tickets = append(set.Tickets, waiting)
	set.QueueEntries = append(set.QueueEntries, entry)
	planTicket(t, set, ticketID, modify, create)
}

func newSyncPorts(t *testing.T) *fakePorts {
	t.Helper()
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "175", "feat"}, [3]string{"cell-2", "176", "feat"})
	planTicket(t, &ports.cells, "ticket-cell-1", []string{"a.go"}, nil)
	planTicket(t, &ports.cells, "ticket-cell-2", []string{"b.go"}, nil)
	addWaitingTicket(t, &ports.cells, "ticket-177", "177", []string{"a.go"}, nil)
	addWaitingTicket(t, &ports.cells, "ticket-178", "178", []string{"c.go"}, nil)
	return ports
}

func newSync(ports *fakePorts) SyncCellsUseCase {
	fork := newForkCellUseCase(ports)
	fork.IDs = &sequenceIDGenerator{next: 100}
	return SyncCellsUseCase{Cells: ports, Fork: fork}
}

func hasCell(ports *fakePorts, issue string) bool {
	for _, group := range ports.cells.Groups {
		if group.Issue() == issue {
			return true
		}
	}
	return false
}

func indexOf(calls []string, call string, last bool) int {
	found := -1
	for i, current := range calls {
		if current == call {
			if !last {
				return i
			}
			found = i
		}
	}
	return found
}

func TestSync_AC1_CellGroupのない開始できるチケットだけを開始し開始済みのCellには触れない(t *testing.T) {
	ports := newSyncPorts(t)

	output, err := newSync(ports).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if got := startedTicketIssues(output.Started); !reflect.DeepEqual(got, []string{"178"}) || len(output.Failed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if !hasCell(ports, "175") || !hasCell(ports, "176") || !hasCell(ports, "178") || hasCell(ports, "177") {
		t.Fatalf("groups = %#v", ports.cells.Groups)
	}
	for _, call := range ports.calls {
		if call == "source:clean" || call == "celldir:remove" || call == "workspace:clean" || call == "containers:clean" {
			t.Fatalf("sync cleaned a cell: %q", ports.calls)
		}
	}
}

func TestSync_AC1_チケットを消したCellを片付けずに残す(t *testing.T) {
	ports := newSyncPorts(t)
	if err := (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "175"}); err != nil {
		t.Fatal(err)
	}

	output, err := newSync(ports).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if got := startedTicketIssues(output.Started); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("started = %#v", got)
	}
	if !hasCell(ports, "175") || indexOf(ports.calls, "source:clean", false) >= 0 {
		t.Fatalf("groups = %#v, calls = %q", ports.cells.Groups, ports.calls)
	}
}

func TestSyncは何度実行しても同じで2回目は何も開始しない(t *testing.T) {
	ports := newSyncPorts(t)
	uc := newSync(ports)
	if _, err := uc.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	cells := copyCellSet(ports.cells)

	second, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(second, SyncCellsOutput{}) || !reflect.DeepEqual(ports.cells, cells) {
		t.Fatalf("second sync changed something: %#v", second)
	}
}

type failingLoadCells struct {
	*fakePorts
	err error
}

func (f failingLoadCells) LoadCells(context.Context) (CellSet, error) {
	return CellSet{}, f.err
}

func TestSyncは状態を読めなければエラーにして何も開始しない(t *testing.T) {
	loadErr := errors.New("load cells")
	ports := newSyncPorts(t)
	uc := newSync(ports)
	uc.Cells = failingLoadCells{fakePorts: ports, err: loadErr}

	output, err := uc.Execute(context.Background())

	if !errors.Is(err, loadErr) || len(output.Started) != 0 || hasCell(ports, "178") {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
}
