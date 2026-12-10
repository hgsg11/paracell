package ticket

import (
	"errors"
	"testing"
	"time"
)

type transition struct {
	name    string
	apply   func(*Ticket) error
	allowed map[TicketStatus]TicketStatus
}

func transitions() []transition {
	return []transition{
		{"Start", (*Ticket).Start, map[TicketStatus]TicketStatus{StatusQueued: StatusImplementing}},
		{"Drop", (*Ticket).Drop, map[TicketStatus]TicketStatus{StatusQueued: StatusDropped}},
		{"OpenReview", func(t *Ticket) error { return t.OpenReview(7) },
			map[TicketStatus]TicketStatus{StatusImplementing: StatusInReview}},
		{"Complete", (*Ticket).Complete, map[TicketStatus]TicketStatus{StatusInReview: StatusDone}},
		{"Abandon", (*Ticket).Abandon, map[TicketStatus]TicketStatus{StatusInReview: StatusAbandoned, StatusNeedsHuman: StatusAbandoned}},
		{"Escalate", (*Ticket).Escalate, map[TicketStatus]TicketStatus{StatusImplementing: StatusNeedsHuman, StatusInReview: StatusNeedsHuman}},
		{"Retry", (*Ticket).Retry, map[TicketStatus]TicketStatus{StatusNeedsHuman: StatusImplementing}},
	}
}

func allStatuses() []TicketStatus {
	return []TicketStatus{StatusQueued, StatusImplementing, StatusInReview, StatusNeedsHuman, StatusDone, StatusAbandoned, StatusDropped}
}

func ticketIn(t *testing.T, status TicketStatus) Ticket {
	t.Helper()
	created, err := NewTicket("212")
	if err != nil {
		t.Fatal(err)
	}
	created.status = status
	return created
}

func TestTicket_AC2_許される遷移は状態を進める(t *testing.T) {
	for _, tr := range transitions() {
		for from, to := range tr.allowed {
			t.Run(tr.name+"_"+string(from), func(t *testing.T) {
				subject := ticketIn(t, from)

				err := tr.apply(&subject)

				if err != nil {
					t.Fatalf("%s from %s returned %v", tr.name, from, err)
				}
				if subject.Status() != to {
					t.Fatalf("%s from %s moved to %s, want %s", tr.name, from, subject.Status(), to)
				}
			})
		}
	}
}

func TestTicket_AC2_許されない遷移は拒否して状態を変えない(t *testing.T) {
	for _, tr := range transitions() {
		for _, from := range allStatuses() {
			if _, ok := tr.allowed[from]; ok {
				continue
			}
			t.Run(tr.name+"_"+string(from), func(t *testing.T) {
				subject := ticketIn(t, from)

				err := tr.apply(&subject)

				if !errors.Is(err, ErrTransitionRejected) {
					t.Fatalf("%s from %s returned %v, want ErrTransitionRejected", tr.name, from, err)
				}
				if subject.Status() != from {
					t.Fatalf("%s from %s changed status to %s", tr.name, from, subject.Status())
				}
			})
		}
	}
}

func TestTicket_AC2_NewTicketはQueuedで始まり空のissueを拒否する(t *testing.T) {
	created, err := NewTicket(" 212 ")
	if err != nil || created.Status() != StatusQueued || created.Issue() != "212" {
		t.Fatalf("NewTicket = %+v, %v; want Queued ticket 212", created, err)
	}

	_, err = NewTicket("  ")

	if err == nil {
		t.Fatal("NewTicket accepted an empty issue")
	}
}

func TestTicket_AC2_OpenReviewは正でないPR番号を拒否して状態を変えない(t *testing.T) {
	for _, number := range []int{0, -1} {
		subject := ticketIn(t, StatusImplementing)

		err := subject.OpenReview(number)

		if err == nil || subject.Status() != StatusImplementing {
			t.Fatalf("OpenReview(%d) = %v with status %s", number, err, subject.Status())
		}
		if subject.PullRequest() != 0 {
			t.Fatalf("ticket kept pull request %d after a rejected OpenReview", subject.PullRequest())
		}
	}
}

func TestTicket_AC2_OpenReviewはPRを覚える(t *testing.T) {
	subject := ticketIn(t, StatusImplementing)

	if err := subject.OpenReview(9); err != nil {
		t.Fatal(err)
	}

	if got := subject.PullRequest(); got != 9 {
		t.Fatalf("PullRequest() = %d, want 9", got)
	}
}

func TestTicket_AC3_CanEscalateはEscalateできる状態だけ真を返す(t *testing.T) {
	for _, status := range allStatuses() {
		subject := ticketIn(t, status)
		probe := subject

		got := subject.CanEscalate()

		if want := probe.Escalate() == nil; got != want {
			t.Errorf("CanEscalate() in %s = %v, want %v", status, got, want)
		}
	}
}

func TestAgentAttempts_AC3_2回失敗すると尽きる(t *testing.T) {
	attempts := AgentAttempts{}

	once := attempts.Fail()
	twice := once.Fail()

	if attempts.IsExhausted() || once.IsExhausted() || !twice.IsExhausted() {
		t.Fatalf("IsExhausted after 0, 1, 2 failures = %v, %v, %v; want false, false, true", attempts.IsExhausted(), once.IsExhausted(), twice.IsExhausted())
	}
}

func TestTicket_AC3_UnhandledFeedbackは対応済みとagentのものを除く(t *testing.T) {
	subject := ticketIn(t, StatusInReview)
	first := Feedback{ID: "c1", Author: "owner", Body: "rename this"}
	fromAgent := Feedback{ID: "c2", Author: "owner", Body: AgentMarker + "\ndone"}
	second := Feedback{ID: "c3", Author: "reviewer", Body: "add a test"}
	subject.HandleFeedback([]Feedback{first})

	got := subject.UnhandledFeedback([]Feedback{first, fromAgent, second})

	if len(got) != 1 || got[0] != second {
		t.Fatalf("UnhandledFeedback = %+v, want only %+v", got, second)
	}
}

func TestTicket_AC3_HandleFeedbackは元のTicketの対応済みを共有しない(t *testing.T) {
	original := ticketIn(t, StatusInReview)
	original.HandleFeedback([]Feedback{{ID: "c1"}})
	copied := original

	copied.HandleFeedback([]Feedback{{ID: "c2"}})

	if got := original.UnhandledFeedback([]Feedback{{ID: "c2"}}); len(got) != 1 {
		t.Fatalf("original ticket saw c2 as handled: %+v", got)
	}
}

func TestTicketStatus_AC2_NewTicketStatusは既知の状態だけを受け付ける(t *testing.T) {
	for _, status := range allStatuses() {
		if got, err := NewTicketStatus(string(status)); err != nil || got != status {
			t.Errorf("NewTicketStatus(%q) = %q, %v", status, got, err)
		}
	}

	if _, err := NewTicketStatus("Merged"); err == nil {
		t.Fatal("NewTicketStatus accepted an unknown status")
	}
}

func TestTicketStatus_AC2_IsFinalは終わった状態だけ真を返す(t *testing.T) {
	final := map[TicketStatus]bool{StatusDone: true, StatusAbandoned: true, StatusDropped: true}
	for _, status := range allStatuses() {
		if got := status.IsFinal(); got != final[status] {
			t.Errorf("%s.IsFinal() = %v", status, got)
		}
	}
}

func TestPullRequestState_AC3_NewPullRequestStateはghの状態だけを受け付ける(t *testing.T) {
	for _, value := range []string{"OPEN", "MERGED", "CLOSED"} {
		if got, err := NewPullRequestState(value); err != nil || string(got) != value {
			t.Errorf("NewPullRequestState(%q) = %q, %v", value, got, err)
		}
	}

	if _, err := NewPullRequestState("DRAFT"); err == nil {
		t.Fatal("NewPullRequestState accepted DRAFT")
	}
}

func TestStartResult_AC3_NewStartResultは既知の結果だけを受け付ける(t *testing.T) {
	for _, result := range []StartResult{StartResultStarted, StartResultWaiting, StartResultAlreadyStarted} {
		if got, err := NewStartResult(string(result)); err != nil || got != result {
			t.Errorf("NewStartResult(%q) = %q, %v", result, got, err)
		}
	}

	if _, err := NewStartResult("blocked"); err == nil {
		t.Fatal("NewStartResult accepted an unknown result")
	}
}

func TestStartResult_AC3_開始と開始済みだけがCellを持つ(t *testing.T) {
	want := map[StartResult]bool{StartResultStarted: true, StartResultAlreadyStarted: true, StartResultWaiting: false}
	for result, hasCell := range want {
		if got := result.HasCell(); got != hasCell {
			t.Errorf("%s.HasCell() = %v, want %v", result, got, hasCell)
		}
	}
}

func TestIssues_AC3_QueueCandidatesは未登録で失敗ラベルのないissueを古い順に返す(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	issues := Issues{
		{Number: "3", CreatedAt: base.Add(2 * time.Hour)},
		{Number: "1", CreatedAt: base},
		{Number: "2", CreatedAt: base.Add(time.Hour), Labels: []string{"factory-failed"}},
		{Number: "4", CreatedAt: base.Add(-time.Hour)},
		{Number: "5", CreatedAt: base.Add(3 * time.Hour)},
	}
	registered := RegisteredTickets{{Issue: "4", Started: true}}

	got := issues.QueueCandidates(registered, "factory-failed")

	var numbers []string
	for _, issue := range got {
		numbers = append(numbers, issue.Number)
	}
	if want := []string{"1", "3", "5"}; len(numbers) != len(want) || numbers[0] != want[0] || numbers[1] != want[1] || numbers[2] != want[2] {
		t.Fatalf("QueueCandidates = %v, want %v", numbers, want)
	}
}

func TestIssues_AC3_失敗ラベルが空なら空ラベルのissueも候補にする(t *testing.T) {
	got := Issues{{Number: "1", Labels: []string{""}}}.QueueCandidates(nil, "")

	if len(got) != 1 {
		t.Fatalf("QueueCandidates = %+v", got)
	}
}

func TestRegisteredTickets_AC3_待っているissueを返し登録済みかを答える(t *testing.T) {
	registered := RegisteredTickets{{Issue: "1", Started: true}, {Issue: "2"}, {Issue: "3"}}

	waiting := registered.WaitingIssues()

	if len(waiting) != 2 || waiting[0] != "2" || waiting[1] != "3" {
		t.Fatalf("WaitingIssues = %v, want [2 3]", waiting)
	}
	if !registered.Contains("3") || registered.Contains("9") {
		t.Fatal("Contains does not match the registered issues")
	}
}

func TestRegisteredTickets_AC3_StartedIssuesは開始済みのissueだけを返す(t *testing.T) {
	registered := RegisteredTickets{{Issue: "1", Started: true}, {Issue: "2"}, {Issue: "3", Started: true}}

	started := registered.StartedIssues()

	if len(started) != 2 || started[0] != "1" || started[1] != "3" {
		t.Fatalf("StartedIssues = %v, want [1 3]", started)
	}
}

func TestImplementingSlots_AC3_上限まで取れる(t *testing.T) {
	slots, err := NewImplementingSlots(2, 1)
	if err != nil {
		t.Fatal(err)
	}

	slots = slots.Take()

	if slots.HasFree() {
		t.Fatal("slots still free after reaching maxImplementing")
	}
	if over, _ := NewImplementingSlots(1, 3); over.HasFree() {
		t.Fatal("slots free while more tickets than the limit are implementing")
	}
	if _, err := NewImplementingSlots(0, 0); err == nil {
		t.Fatal("NewImplementingSlots accepted a limit of 0")
	}
}

func TestAbandonResult_AC3_理由があれば拒否とみなす(t *testing.T) {
	if (AbandonResult{}).IsRejected() || !(AbandonResult{RejectedReason: "dependents"}).IsRejected() {
		t.Fatal("IsRejected does not follow RejectedReason")
	}
}
