package service

import (
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/template"
)

func enqueueCellTest(q queue.Queue, groups []cell.CellGroup, id, issue string, create string, note string) (queue.Queue, queue.QueueEntry, error) {
	path, _ := queue.NewWorkspacePath(create)
	plan, _ := queue.NewChangePlan(nil, []queue.WorkspacePath{path})
	request, _ := queue.NewForkRequest("feat", "", "", note)
	return EnqueueCellService(q, groups, id, issue, plan, request, queue.NewExistingPaths(nil))
}

func TestEnqueueCellServiceはエントリを追加し元のQueueを変えない(t *testing.T) {
	// Arrange
	q := queue.NewQueue()

	// Act
	next, entry, err := enqueueCellTest(q, nil, "e1", "1", "a.go", "")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if entry.Issue != "1" || len(next.Entries) != 1 || len(q.Entries) != 0 {
		t.Fatalf("entry = %#v, next = %#v, q = %#v", entry, next.Entries, q.Entries)
	}
}

func TestEnqueueCellServiceは別のissueで同じCell名になるエントリを拒否する(t *testing.T) {
	// Arrange
	q, _, err := enqueueCellTest(queue.NewQueue(), nil, "e1", "feature 109", "a.go", "")
	if err != nil {
		t.Fatal(err)
	}

	// Act
	_, _, err = enqueueCellTest(q, nil, "e2", "feature/109", "b.go", "")

	// Assert
	if err == nil || !strings.Contains(err.Error(), `queue entry with cell name "feature-109" already exists`) {
		t.Fatalf("err = %v, want the cell name error", err)
	}
	if len(q.Entries) != 1 {
		t.Fatalf("entries = %#v", q.Entries)
	}
}

func TestEnqueueCellServiceは同じissueをCell名より先にissueの重複として拒否する(t *testing.T) {
	// Arrange
	q, _, err := enqueueCellTest(queue.NewQueue(), nil, "e1", "1", "a.go", "")
	if err != nil {
		t.Fatal(err)
	}

	// Act
	_, _, err = enqueueCellTest(q, nil, "e2", "1", "b.go", "")

	// Assert
	if err == nil || !strings.Contains(err.Error(), `queue entry for issue "1" already exists`) {
		t.Fatalf("err = %v, want the issue error", err)
	}
}

func TestEnqueueCellServiceはCellGroupが使うissueとCell名を拒否する(t *testing.T) {
	// Arrange
	group, err := cell.NewCellGroup("g1", "feature 109", "sample", "feat", template.Git, template.None, template.NoNotification, "")
	if err != nil {
		t.Fatal(err)
	}

	for _, issue := range []string{"feature 109", "feature/109"} {
		// Act
		_, _, err := enqueueCellTest(queue.NewQueue(), []cell.CellGroup{group}, "e1", issue, "a.go", "")

		// Assert
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("issue %q: err = %v", issue, err)
		}
	}
}

func TestEnqueueCellServiceはNoteをCellGroupのルールで正規化し違反を拒否する(t *testing.T) {
	// Act
	_, entry, err := enqueueCellTest(queue.NewQueue(), nil, "e1", "1", "a.go", "  API\t実装 ")

	// Assert
	if err != nil || entry.Request.Note != "API 実装" {
		t.Fatalf("entry = %#v, err = %v", entry, err)
	}
	if _, _, err := enqueueCellTest(queue.NewQueue(), nil, "e1", "1", "a.go", strings.Repeat("x", 21)); err == nil {
		t.Fatal("long note accepted")
	}
}
