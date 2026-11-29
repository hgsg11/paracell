package service

import (
	"errors"
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/template"
)

func newFinishTestCells(t *testing.T, queueEntryID string) (cell.CommanderCell, cell.CellGroup) {
	t.Helper()
	group, err := cell.NewCellGroup("g1", "1", "sample", "feat", template.Git, template.None, template.NoNotification, queueEntryID)
	if err != nil {
		t.Fatal(err)
	}
	commander, err := cell.NewCommanderCell("c1", group.ID, cell.NewWorkspace(template.Tmux, nil))
	if err != nil {
		t.Fatal(err)
	}
	return commander, group
}

func newFinishTestReviews(t *testing.T) []review.Review {
	t.Helper()
	var reviews []review.Review
	for _, groupID := range []string{"g1", "g2"} {
		r, err := review.NewReview("r-"+groupID, groupID, []review.PullRequestRef{{TargetCellID: "t-" + groupID, Number: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		reviews = append(reviews, r)
	}
	return reviews
}

func reviewGroupIDs(reviews []review.Review) []string {
	var ids []string
	for _, r := range reviews {
		ids = append(ids, r.CellGroupID)
	}
	return ids
}

func TestFinishCommanderCellServiceはCellをmergedにしReviewと開始元のエントリを取り除く(t *testing.T) {
	commander, group := newFinishTestCells(t, "e1")
	reviews := newFinishTestReviews(t)
	q := queue.NewQueue()
	enqueueTest(t, &q, "e1", "1", nil, []string{"a.go"})
	enqueueTest(t, &q, "e2", "2", []string{"a.go"}, nil)

	finished, err := FinishCommanderCellService(commander, group, reviews, q, (*cell.CommanderCell).MarkMerged)

	if err != nil {
		t.Fatal(err)
	}
	if finished.Commander.Progress != cell.Merged {
		t.Fatalf("progress = %q, want merged", finished.Commander.Progress)
	}
	if got := reviewGroupIDs(finished.Reviews); !reflect.DeepEqual(got, []string{"g2"}) {
		t.Fatalf("reviews = %#v, want [g2]", got)
	}
	if got := issuesOf(finished.Queue.Entries); !reflect.DeepEqual(got, []string{"2"}) {
		t.Fatalf("queue = %#v, want [2]", got)
	}
	if commander.Progress != cell.InProgress || !reflect.DeepEqual(reviewGroupIDs(reviews), []string{"g1", "g2"}) || !reflect.DeepEqual(issuesOf(q.Entries), []string{"1", "2"}) {
		t.Fatal("the arguments were changed")
	}
}

// A direct fork, or an entry that is already gone, has no entry to release.
func TestFinishCommanderCellServiceは開始元のエントリがなくてもCellをabandonedにする(t *testing.T) {
	for name, queueEntryID := range map[string]string{"direct fork": "", "entry already removed": "gone"} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			commander, group := newFinishTestCells(t, queueEntryID)
			reviews := newFinishTestReviews(t)
			q := queue.NewQueue()
			enqueueTest(t, &q, "e2", "2", nil, []string{"a.go"})

			// Act
			finished, err := FinishCommanderCellService(commander, group, reviews, q, (*cell.CommanderCell).MarkAbandoned)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if finished.Commander.Progress != cell.Abandoned {
				t.Fatalf("progress = %q, want abandoned", finished.Commander.Progress)
			}
			if got := reviewGroupIDs(finished.Reviews); !reflect.DeepEqual(got, []string{"g2"}) {
				t.Fatalf("reviews = %#v, want [g2]", got)
			}
			if got := issuesOf(finished.Queue.Entries); !reflect.DeepEqual(got, []string{"2"}) {
				t.Fatalf("queue = %#v, want [2]", got)
			}
			if commander.Progress != cell.InProgress || !reflect.DeepEqual(reviewGroupIDs(reviews), []string{"g1", "g2"}) || !reflect.DeepEqual(issuesOf(q.Entries), []string{"2"}) {
				t.Fatal("the arguments were changed")
			}
		})
	}
}

func TestFinishCommanderCellServiceは変更を拒否されたら結果を返さない(t *testing.T) {
	commander, group := newFinishTestCells(t, "e1")
	q := queue.NewQueue()
	enqueueTest(t, &q, "e1", "1", nil, []string{"a.go"})
	rejected := errors.New("rejected")

	finished, err := FinishCommanderCellService(commander, group, newFinishTestReviews(t), q, func(*cell.CommanderCell) error { return rejected })

	if !errors.Is(err, rejected) {
		t.Fatalf("err = %v, want rejected", err)
	}
	if !reflect.DeepEqual(finished, FinishedCommanderCell{}) || len(q.Entries) != 1 {
		t.Fatalf("finished = %#v, queue = %#v", finished, q.Entries)
	}
}

func TestFinishCommanderCellServiceは終わらない変更を拒否してエントリを残す(t *testing.T) {
	// Arrange
	commander, group := newFinishTestCells(t, "e1")
	q := queue.NewQueue()
	enqueueTest(t, &q, "e1", "1", nil, []string{"a.go"})

	// Act
	finished, err := FinishCommanderCellService(commander, group, newFinishTestReviews(t), q, (*cell.CommanderCell).MarkInReview)

	// Assert
	if err == nil {
		t.Fatal("an unfinished Cell was accepted")
	}
	if !reflect.DeepEqual(finished, FinishedCommanderCell{}) || len(q.Entries) != 1 {
		t.Fatalf("finished = %#v, queue = %#v", finished, q.Entries)
	}
}

func TestFinishCommanderCellServiceは別のCellGroupのCellを拒否する(t *testing.T) {
	// Arrange
	commander, _ := newFinishTestCells(t, "e1")
	other, err := cell.NewCellGroup("g2", "2", "sample", "feat", template.Git, template.None, template.NoNotification, "e2")
	if err != nil {
		t.Fatal(err)
	}
	q := queue.NewQueue()
	enqueueTest(t, &q, "e2", "2", nil, []string{"a.go"})

	// Act
	finished, err := FinishCommanderCellService(commander, other, newFinishTestReviews(t), q, (*cell.CommanderCell).MarkMerged)

	// Assert
	if err == nil {
		t.Fatal("a Cell of another CellGroup was accepted")
	}
	if !reflect.DeepEqual(finished, FinishedCommanderCell{}) || len(q.Entries) != 1 {
		t.Fatalf("finished = %#v, queue = %#v", finished, q.Entries)
	}
}
