package workflow_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
)

func readyIssue(number string) ticket.Issue {
	return ticket.Issue{Number: number, Column: "実装待ち", State: ticket.IssueOpen, CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
}

func closedAsNotPlanned(number string, column string) ticket.Issue {
	return ticket.Issue{Number: number, Column: column, State: ticket.IssueClosedAsNotPlanned}
}

func TestEnqueue_AC2_実装待ちのissueを登録してticket_enqueuedをticketとdispatchへ発行する(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{readyIssue("10")}
	fakes.agent.accepts["10"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []string{"ticket-10 ticket.enqueued", "dispatch ticket.enqueued"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if want := []string{factoryworkflow.TicketWorkflowName, factoryworkflow.DispatchWorkflowName}; !slices.Equal(fakes.events.workflowTypes(), want) {
		t.Fatalf("workflow types = %v, want signal-with-start of %v", fakes.events.workflowTypes(), want)
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want none", fakes.board.reported())
	}
}

func TestEnqueue_AC2_中身が原因の拒否は要対応ラベルとコメントを依頼しカードを実装待ちに残す(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{readyIssue("11")}
	fakes.agent.queueReport = ticket.QueueReport{Result: ticket.QueueResultRejected, Message: "no file matches the ticket"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []failureReport{{issue: "11", stage: "実装待ち", message: "no file matches the ticket"}}; !slices.Equal(fakes.board.reported(), want) {
		t.Fatalf("failures = %+v, want %+v", fakes.board.reported(), want)
	}
	if len(fakes.events.targets()) != 0 || len(fakes.board.columns("11")) != 0 {
		t.Fatalf("deliveries = %v, moves = %v; want none", fakes.events.targets(), fakes.board.columns("11"))
	}
}

func TestEnqueue_AC2_前提のチケット待ちの拒否は何もしない(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{readyIssue("12")}
	fakes.agent.queueReport = ticket.QueueReport{Result: ticket.QueueResultDeferred, Message: "ticket 40 is not queued yet"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if len(fakes.board.reported()) != 0 || len(fakes.events.targets()) != 0 || len(fakes.board.columns("12")) != 0 {
		t.Fatalf("failures = %+v, deliveries = %v, moves = %v; want nothing", fakes.board.reported(), fakes.events.targets(), fakes.board.columns("12"))
	}
}

func TestEnqueue_AC2_queuedと報告されても登録がなければ要対応にせずworkflowのエラーにする(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{readyIssue("15")}
	fakes.agent.queueReport = ticket.QueueReport{Result: ticket.QueueResultQueued, Message: "queued 15"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "queue issue 15: the agent reported queued but the engine has no ticket") {
		t.Fatalf("workflow error = %v, want the mismatch of issue 15", err)
	}
	if len(fakes.board.reported()) != 0 || len(fakes.events.targets()) != 0 {
		t.Fatalf("failures = %+v, deliveries = %v; want none", fakes.board.reported(), fakes.events.targets())
	}
}

func TestEnqueue_AC2_一時的なエラーは要対応にせず次のissueを続けてworkflowのエラーにする(t *testing.T) {
	fakes := newFakes()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	first := readyIssue("13")
	second := readyIssue("14")
	second.CreatedAt = base.Add(time.Hour)
	fakes.board.issues = ticket.Issues{first, second}
	fakes.agent.queueErr = errors.New("claude exited with status 1")
	fakes.agent.accepts["14"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "queue issue 13") || !strings.Contains(err.Error(), "claude exited with status 1") {
		t.Fatalf("workflow error = %v, want the queue error of issue 13", err)
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want none for a transient error", fakes.board.reported())
	}
	if want := []string{"ticket-14 ticket.enqueued", "dispatch ticket.enqueued"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestEnqueue_AC2_要対応付きと登録済みと実装待ち以外のissueはagentに渡さない(t *testing.T) {
	fakes := newFakes()
	labeled := readyIssue("15")
	labeled.Labels = []string{"要対応"}
	planning := readyIssue("17")
	planning.Column = "計画中"
	fakes.board.issues = ticket.Issues{labeled, readyIssue("16"), planning}
	fakes.engine.tickets = ticket.RegisteredTickets{{Issue: "16"}}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if len(fakes.agent.queued) != 0 || len(fakes.events.targets()) != 0 || len(fakes.board.reported()) != 0 {
		t.Fatalf("queued = %v, deliveries = %v, failures = %+v; want nothing", fakes.agent.queued, fakes.events.targets(), fakes.board.reported())
	}
}

func TestEnqueue_AC5_拒否したissueは次の回に要対応で飛ばしコメントを重ねない(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{readyIssue("18")}
	fakes.agent.queueReport = ticket.QueueReport{Result: ticket.QueueResultRejected, Message: "no file matches the ticket"}
	first := newEnvironment(t, testSettings(), fakes)
	first.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)
	requireCompleted(t, first)
	second := newEnvironment(t, testSettings(), fakes)

	second.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, second)
	if len(fakes.board.reported()) != 1 || len(fakes.agent.queued) != 1 {
		t.Fatalf("failures = %+v, queue runs = %v; want one of each", fakes.board.reported(), fakes.agent.queued)
	}
}

func TestEnqueue_AC2_要対応が外れたissueは次の回にもう一度agentに渡す(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{readyIssue("19")}
	fakes.agent.queueReport = ticket.QueueReport{Result: ticket.QueueResultRejected, Message: "no file matches the ticket"}
	first := newEnvironment(t, testSettings(), fakes)
	first.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)
	requireCompleted(t, first)
	fakes.board.removeLabels("19")
	fakes.agent.accepts["19"] = true
	second := newEnvironment(t, testSettings(), fakes)

	second.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, second)
	if want := []string{"19", "19"}; !slices.Equal(fakes.agent.queued, want) {
		t.Fatalf("queue runs = %v, want %v", fakes.agent.queued, want)
	}
	if want := []string{"ticket-19 ticket.enqueued", "dispatch ticket.enqueued"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestEnqueue_AC2_古いissueから順にagentへ渡す(t *testing.T) {
	fakes := newFakes()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := readyIssue("21")
	newer.CreatedAt = base.Add(time.Hour)
	older := readyIssue("20")
	fakes.board.issues = ticket.Issues{newer, older}
	fakes.agent.accepts["20"] = true
	fakes.agent.accepts["21"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []string{"20", "21"}; !slices.Equal(fakes.agent.queued, want) {
		t.Fatalf("queued = %v, want %v", fakes.agent.queued, want)
	}
}

func TestEnqueue_AC4_Ticketでないissueがnot_plannedで閉じられたら実装対象外にするだけ(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{closedAsNotPlanned("22", "計画中"), closedAsNotPlanned("23", "実装待ち"), closedAsNotPlanned("24", "実装対象外")}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	moved := []string{}
	for _, issue := range []string{"22", "23", "24"} {
		for _, column := range fakes.board.columns(issue) {
			moved = append(moved, issue+" "+column)
		}
	}
	if want := []string{"22 実装対象外", "23 実装対象外"}; !slices.Equal(moved, want) {
		t.Fatalf("moves = %v, want %v", moved, want)
	}
	if len(fakes.agent.queued) != 0 || len(fakes.events.targets()) != 0 {
		t.Fatalf("queued = %v, deliveries = %v; want nothing", fakes.agent.queued, fakes.events.targets())
	}
}

func TestEnqueue_AC4_Ticketのissueがnot_plannedで閉じられたらticketにnot_plannedを送る(t *testing.T) {
	fakes := newFakes()
	labeled := closedAsNotPlanned("27", "PRレビュー中")
	labeled.Labels = []string{"要対応"}
	fakes.board.issues = ticket.Issues{closedAsNotPlanned("25", "キュー済み"), closedAsNotPlanned("26", "実装中"), labeled}
	fakes.engine.tickets = ticket.RegisteredTickets{{Issue: "25"}, {Issue: "26", Started: true}, {Issue: "27", Started: true}}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []string{"ticket-25 ticket.not-planned", "ticket-26 ticket.not-planned"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if want := []string{"", ""}; !slices.Equal(fakes.events.workflowTypes(), want) {
		t.Fatalf("workflow types = %v, want signals to running workflows only", fakes.events.workflowTypes())
	}
}

func TestEnqueue_AC3_開始前のカードを計画中か実装対象外に戻されたらticketにwithdrawを送る(t *testing.T) {
	fakes := newFakes()
	planning := readyIssue("28")
	planning.Column = "計画中"
	notPlanned := readyIssue("29")
	notPlanned.Column = "実装対象外"
	started := readyIssue("30")
	started.Column = "計画中"
	fakes.board.issues = ticket.Issues{planning, notPlanned, started}
	fakes.engine.tickets = ticket.RegisteredTickets{{Issue: "28"}, {Issue: "29"}, {Issue: "30", Started: true}}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []string{"ticket-28 ticket.withdraw", "ticket-29 ticket.withdraw"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestEnqueue_AC4_実装対象外への移動に失敗しても要対応にせず次のissueを続けてworkflowのエラーにする(t *testing.T) {
	fakes := newFakes()
	fakes.board.issues = ticket.Issues{closedAsNotPlanned("31", "計画中"), closedAsNotPlanned("32", "実装待ち"), readyIssue("33")}
	fakes.board.moveErrs["31"] = errors.New("gh: missing the project scope")
	fakes.agent.accepts["33"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "show issue 31 as 実装対象外 on the board") || !strings.Contains(err.Error(), "missing the project scope") {
		t.Fatalf("workflow error = %v, want the failed move of issue 31", err)
	}
	if want := []string{"実装対象外"}; !slices.Equal(fakes.board.columns("32"), want) {
		t.Fatalf("moves of issue 32 = %v, want %v", fakes.board.columns("32"), want)
	}
	if want := []string{"ticket-33 ticket.enqueued", "dispatch ticket.enqueued"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.board.reported())
	}
}

func TestEnqueue_AC4_ticketへの通知に失敗しても要対応にせず次のissueを続けてworkflowのエラーにする(t *testing.T) {
	fakes := newFakes()
	withdrawn := readyIssue("35")
	withdrawn.Column = "計画中"
	fakes.board.issues = ticket.Issues{closedAsNotPlanned("34", "キュー済み"), withdrawn, readyIssue("36")}
	fakes.engine.tickets = ticket.RegisteredTickets{{Issue: "34"}, {Issue: "35"}}
	fakes.events.deliverErrs["ticket-34"] = errors.New("temporal unavailable")
	fakes.events.deliverErrs["ticket-35"] = errors.New("temporal unavailable")
	fakes.agent.accepts["36"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	err := env.GetWorkflowError()
	if err == nil || !strings.Contains(err.Error(), "ticket.not-planned to ticket-34") || !strings.Contains(err.Error(), "ticket.withdraw to ticket-35") {
		t.Fatalf("workflow error = %v, want both failed signals", err)
	}
	if want := []string{"ticket-36 ticket.enqueued", "dispatch ticket.enqueued"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.board.reported())
	}
}
