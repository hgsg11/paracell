package ticket

import (
	"slices"
	"testing"
	"time"
)

func testColumns(t *testing.T) BoardColumns {
	t.Helper()
	columns, err := NewBoardColumns("計画中", "実装待ち", "キュー済み", "実装中", "PRレビュー中", "Done", "実装対象外")
	if err != nil {
		t.Fatal(err)
	}
	return columns
}

func numbers(issues Issues) []string {
	var got []string
	for _, issue := range issues {
		got = append(got, issue.Number)
	}
	return got
}

func TestIssues_AC2_QueueCandidatesは実装待ちで未登録かつ要対応のないopenのissueを古い順に返す(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	issues := Issues{
		{Number: "3", Column: "実装待ち", State: IssueOpen, CreatedAt: base.Add(2 * time.Hour)},
		{Number: "1", Column: "実装待ち", State: IssueOpen, CreatedAt: base},
		{Number: "2", Column: "実装待ち", State: IssueOpen, CreatedAt: base.Add(time.Hour), Labels: []string{"要対応"}},
		{Number: "4", Column: "実装待ち", State: IssueOpen, CreatedAt: base.Add(-time.Hour)},
		{Number: "5", Column: "計画中", State: IssueOpen, CreatedAt: base},
		{Number: "6", Column: "実装待ち", State: IssueClosed, CreatedAt: base},
	}
	registered := RegisteredTickets{{Issue: "4", Started: true}}

	got := issues.QueueCandidates(registered, "実装待ち", "要対応")

	if want := []string{"1", "3"}; !slices.Equal(numbers(got), want) {
		t.Fatalf("QueueCandidates = %v, want %v", numbers(got), want)
	}
}

func TestIssues_AC3_WithdrawnTicketsは計画中か実装対象外に戻された開始前のチケットを返す(t *testing.T) {
	issues := Issues{
		{Number: "1", Column: "計画中", State: IssueOpen},
		{Number: "2", Column: "実装対象外", State: IssueOpen},
		{Number: "3", Column: "実装待ち", State: IssueOpen},
		{Number: "4", Column: "計画中", State: IssueOpen},
		{Number: "5", Column: "計画中", State: IssueOpen},
		{Number: "6", Column: "実装対象外", State: IssueClosedAsNotPlanned},
	}
	registered := RegisteredTickets{{Issue: "1"}, {Issue: "2"}, {Issue: "3"}, {Issue: "4", Started: true}, {Issue: "6"}}

	got := issues.WithdrawnTickets(registered, testColumns(t))

	if want := []string{"1", "2"}; !slices.Equal(got, want) {
		t.Fatalf("WithdrawnTickets = %v, want %v", got, want)
	}
}

func TestIssues_AC4_NotPlannedTicketsはnot_plannedで閉じた登録済みのチケットを要対応を除きカードの列に関わらず返す(t *testing.T) {
	issues := Issues{
		{Number: "1", Column: "キュー済み", State: IssueClosedAsNotPlanned},
		{Number: "2", Column: "実装中", State: IssueClosedAsNotPlanned, Labels: []string{"要対応"}},
		{Number: "3", Column: "PRレビュー中", State: IssueClosed},
		{Number: "4", Column: "実装対象外", State: IssueClosedAsNotPlanned},
		{Number: "5", Column: "実装待ち", State: IssueClosedAsNotPlanned},
		{Number: "6", Column: "PRレビュー中", State: IssueClosedAsNotPlanned},
	}
	registered := RegisteredTickets{{Issue: "1"}, {Issue: "2", Started: true}, {Issue: "3", Started: true}, {Issue: "4"}, {Issue: "6", Started: true}}

	got := issues.NotPlannedTickets(registered, "要対応")

	if want := []string{"1", "4", "6"}; !slices.Equal(got, want) {
		t.Fatalf("NotPlannedTickets = %v, want %v", got, want)
	}
}

func TestIssues_AC4_NotPlannedCardsはnot_plannedで閉じた未登録のissueを終わった列を除いて返す(t *testing.T) {
	issues := Issues{
		{Number: "1", Column: "計画中", State: IssueClosedAsNotPlanned},
		{Number: "2", Column: "実装待ち", State: IssueClosedAsNotPlanned},
		{Number: "3", Column: "実装対象外", State: IssueClosedAsNotPlanned},
		{Number: "4", Column: "Done", State: IssueClosedAsNotPlanned},
		{Number: "5", Column: "実装待ち", State: IssueClosed},
		{Number: "6", Column: "キュー済み", State: IssueClosedAsNotPlanned},
		{Number: "7", Column: "", State: IssueClosedAsNotPlanned},
	}
	registered := RegisteredTickets{{Issue: "6"}}

	got := issues.NotPlannedCards(registered, testColumns(t))

	if want := []string{"1", "2", "7"}; !slices.Equal(got, want) {
		t.Fatalf("NotPlannedCards = %v, want %v", got, want)
	}
}

func TestIssue_AC2_失敗ラベルが空なら空ラベルのissueも要対応とみなさない(t *testing.T) {
	if (Labels{""}).Has("") {
		t.Fatal("Has matched an empty label")
	}
}

func TestLabels_AC5_ラベルの一覧に失敗ラベルがあるかを答える(t *testing.T) {
	if !(Labels{"bug", "要対応"}).Has("要対応") {
		t.Fatal("Has missed the failure label")
	}
	if (Labels{"bug"}).Has("要対応") {
		t.Fatal("Has matched a missing label")
	}
}

func TestIssueState_AC4_NewIssueStateはGitHubの状態と理由を読み未知の値を拒否する(t *testing.T) {
	cases := []struct {
		state  string
		reason string
		want   IssueState
	}{
		{"OPEN", "", IssueOpen},
		{"OPEN", "REOPENED", IssueOpen},
		{"CLOSED", "NOT_PLANNED", IssueClosedAsNotPlanned},
		{"CLOSED", "COMPLETED", IssueClosed},
		{"CLOSED", "DUPLICATE", IssueClosed},
		{"CLOSED", "", IssueClosed},
	}
	for _, c := range cases {
		if got, err := NewIssueState(c.state, c.reason); err != nil || got != c.want {
			t.Errorf("NewIssueState(%q, %q) = %q, %v, want %q", c.state, c.reason, got, err, c.want)
		}
	}
	for _, rejected := range [][2]string{{"", ""}, {"LOCKED", ""}, {"CLOSED", "SPAM"}} {
		if _, err := NewIssueState(rejected[0], rejected[1]); err == nil {
			t.Errorf("NewIssueState(%q, %q) accepted an unknown value", rejected[0], rejected[1])
		}
	}
}

func TestIssue_AC2_状態のないissueはopenともnot_plannedともみなさない(t *testing.T) {
	issue := Issue{Number: "1"}

	if issue.IsOpen() || issue.IsClosedAsNotPlanned() {
		t.Fatalf("IsOpen = %v, IsClosedAsNotPlanned = %v for an issue without a state", issue.IsOpen(), issue.IsClosedAsNotPlanned())
	}
}

func TestBoardColumns_AC3_各状態をボードの列に写す(t *testing.T) {
	columns := testColumns(t)
	want := map[TicketStatus]string{
		StatusQueued:       "キュー済み",
		StatusImplementing: "実装中",
		StatusInReview:     "PRレビュー中",
		StatusDone:         "Done",
		StatusAbandoned:    "実装対象外",
		StatusDropped:      "実装対象外",
	}
	for status, column := range want {
		if got, err := columns.ColumnOf(status); err != nil || got != column {
			t.Errorf("ColumnOf(%s) = %q, %v, want %q", status, got, err, column)
		}
	}
	if got, err := columns.ColumnOf(TicketStatus("")); err == nil {
		t.Errorf("ColumnOf of an unknown status = %q, want an error", got)
	}
	if columns.Ready() != "実装待ち" || columns.NotPlanned() != "実装対象外" {
		t.Fatalf("Ready = %q, NotPlanned = %q", columns.Ready(), columns.NotPlanned())
	}
}

func TestBoardColumns_AC6_空の名前と重複した名前を拒否する(t *testing.T) {
	if _, err := NewBoardColumns("計画中", " ", "キュー済み", "実装中", "PRレビュー中", "Done", "実装対象外"); err == nil {
		t.Fatal("NewBoardColumns accepted an empty name")
	}
	if _, err := NewBoardColumns("計画中", "実装待ち", "実装待ち", "実装中", "PRレビュー中", "Done", "実装対象外"); err == nil {
		t.Fatal("NewBoardColumns accepted the same name for two stages")
	}
}

func TestQueueResult_AC2_NewQueueResultは既知の結果だけを受け付ける(t *testing.T) {
	for _, result := range []QueueResult{QueueResultQueued, QueueResultRejected, QueueResultDeferred} {
		if got, err := NewQueueResult(string(result)); err != nil || got != result {
			t.Errorf("NewQueueResult(%q) = %q, %v", result, got, err)
		}
	}
	if _, err := NewQueueResult("waiting"); err == nil {
		t.Fatal("NewQueueResult accepted an unknown result")
	}
	if !(QueueReport{Result: QueueResultRejected}).IsRejected() || (QueueReport{Result: QueueResultDeferred}).IsRejected() {
		t.Fatal("IsRejected does not follow the result")
	}
	if !(QueueReport{Result: QueueResultDeferred}).IsDeferred() || (QueueReport{Result: QueueResultQueued}).IsDeferred() {
		t.Fatal("IsDeferred does not follow the result")
	}
}
