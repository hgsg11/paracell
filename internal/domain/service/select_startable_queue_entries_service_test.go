package service

import (
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/template"
)

func enqueueTest(t *testing.T, q *queue.Queue, id, issue string, modify []string, create []string) queue.QueueEntry {
	t.Helper()
	entry, err := q.Enqueue(id, issue, cell.CellNameOf, planOf(t, modify, create), queue.ForkRequest{Template: "feat"}, queue.NewExistingPaths(nil))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func planOf(t *testing.T, modify []string, create []string) queue.ChangePlan {
	t.Helper()
	plan, err := queue.NewChangePlan(pathsOf(t, modify), pathsOf(t, create))
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func pathsOf(t *testing.T, values []string) []queue.WorkspacePath {
	t.Helper()
	var paths []queue.WorkspacePath
	for _, value := range values {
		p, err := queue.NewWorkspacePath(value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return paths
}

func issuesOf(entries []queue.QueueEntry) []string {
	var issues []string
	for _, entry := range entries {
		issues = append(issues, entry.Issue)
	}
	return issues
}

func TestSelectStartableQueueEntriesServiceは待ちでBlockerのないエントリを返す(t *testing.T) {
	q := queue.NewQueue()
	enqueueTest(t, &q, "e1", "1", nil, []string{"a.go"})
	enqueueTest(t, &q, "e2", "2", []string{"a.go"}, nil)
	enqueueTest(t, &q, "e3", "3", nil, []string{"b.go"})
	enqueueTest(t, &q, "e4", "4", []string{"a.go", "b.go"}, nil)
	running, err := cell.NewCellGroup("g1", "1", "sample", "feat", template.Git, template.None, template.NoNotification, "e1")
	if err != nil {
		t.Fatal(err)
	}
	direct, err := cell.NewCellGroup("g9", "9", "sample", "feat", template.Git, template.None, template.NoNotification, "")
	if err != nil {
		t.Fatal(err)
	}
	groups := []cell.CellGroup{direct, running}
	if got := issuesOf(SelectStartableQueueEntriesService(q, groups)); !reflect.DeepEqual(got, []string{"3"}) {
		t.Fatalf("startable = %#v, want [3]", got)
	}
	if err := q.Remove("e1"); err != nil {
		t.Fatal(err)
	}
	if got := issuesOf(SelectStartableQueueEntriesService(q, groups)); !reflect.DeepEqual(got, []string{"2", "3"}) {
		t.Fatalf("startable after remove = %#v, want [2 3]", got)
	}
}

func TestFindQueueEntryCellGroupServiceはエントリから実行中のCellGroupを引く(t *testing.T) {
	direct, _ := cell.NewCellGroup("g1", "1", "sample", "feat", template.Git, template.None, template.NoNotification, "")
	queued, _ := cell.NewCellGroup("g2", "2", "sample", "feat", template.Git, template.None, template.NoNotification, "e2")
	groups := []cell.CellGroup{direct, queued}
	if group, ok := FindQueueEntryCellGroupService(groups, "e2"); !ok || group.ID != "g2" {
		t.Fatalf("group = %#v, ok = %v", group, ok)
	}
	if _, ok := FindQueueEntryCellGroupService(groups, "e1"); ok {
		t.Fatal("waiting entry found a group")
	}
	if _, ok := FindQueueEntryCellGroupService(groups, ""); ok {
		t.Fatal("empty entry id matched a direct fork")
	}
}
