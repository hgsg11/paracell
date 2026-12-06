package review

import (
	"strings"
	"testing"
	"time"
)

func TestReviewのUnhandledEventsはHandledUntilより後のイベントだけを返す(t *testing.T) {
	handled := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	review, err := ReviewFactory{}.Restore("r1", "ticket-1", []RestoredPullRequestRef{{TargetCellID: "t1", Number: "1"}}, handled, 1)
	if err != nil {
		t.Fatal(err)
	}
	events := []Event{{Kind: EventComment, At: handled.Add(-time.Second)}, {Kind: EventComment, At: handled}, {Kind: EventReview, Verdict: VerdictApproved, At: handled.Add(time.Second)}}

	unhandled := review.UnhandledEvents(events)

	if len(unhandled) != 1 || unhandled[0] != events[2] {
		t.Fatalf("unhandled = %#v", unhandled)
	}
}

func TestReviewのAcknowledgeEventsは最も新しいイベントまでHandledUntilを進める(t *testing.T) {
	review, err := NewReview("r1", "ticket-1", []PullRequestRef{{TargetCellID: "t1", Number: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	if err := review.AcknowledgeEvents([]Event{{Kind: EventComment, At: at.Add(time.Hour)}, {Kind: EventComment, At: at}}); err != nil {
		t.Fatal(err)
	}
	if !review.HandledUntil.Equal(at.Add(time.Hour)) {
		t.Fatalf("handled until = %s", review.HandledUntil)
	}
	if err := review.AcknowledgeEvents([]Event{{Kind: EventComment, At: at}}); err != nil {
		t.Fatal(err)
	}
	if !review.HandledUntil.Equal(at.Add(time.Hour)) {
		t.Fatalf("an older event moved handled until back to %s", review.HandledUntil)
	}
}

func TestRequireCommittedは未Commitの変更があるWorktreeを並べて失敗する(t *testing.T) {
	worktrees := []WorktreeChanges{{WorktreePath: "api", Uncommitted: true}, {WorktreePath: "web", Committed: true}, {WorktreePath: "doc", Uncommitted: true, Committed: true}}

	err := RequireCommitted(worktrees)

	if err == nil || !strings.Contains(err.Error(), "uncommitted changes in api, doc") {
		t.Fatalf("err = %v", err)
	}
	if err := RequireCommitted(worktrees[1:2]); err != nil {
		t.Fatalf("committed worktree: %v", err)
	}
}

func TestRequireAnyCommitsはCommitのあるWorktreeが1つもなければ失敗する(t *testing.T) {
	if err := RequireAnyCommits([]WorktreeChanges{{WorktreePath: "api"}, {WorktreePath: "web"}}); err == nil || !strings.Contains(err.Error(), "no target has commits") {
		t.Fatalf("err = %v", err)
	}
	if err := RequireAnyCommits([]WorktreeChanges{{WorktreePath: "api"}, {WorktreePath: "web", Committed: true}}); err != nil {
		t.Fatalf("one committed worktree: %v", err)
	}
}
