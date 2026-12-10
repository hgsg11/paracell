package workflow_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
	"github.com/stretchr/testify/mock"
	temporalactivity "go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
)

func enqueuedEvent(issue string) port.Event {
	return port.Event{Name: factoryworkflow.EventTicketEnqueued, Issue: issue}
}

func openPullRequest(fakes factoryFakes) {
	fakes.tickets.lookup = port.PullRequestLookup{Found: true, Number: 77}
}

func ticketStatus(t *testing.T, env *testsuite.TestWorkflowEnvironment) ticket.TicketStatus {
	t.Helper()
	encoded, err := env.QueryWorkflow(factoryworkflow.QueryTicketStatus)
	if err != nil {
		t.Fatalf("query status: %v", err)
	}
	var status string
	if err := encoded.Get(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	return ticket.TicketStatus(status)
}

func signalStarted(env *testsuite.TestWorkflowEnvironment, issue string) {
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.EventTicketStarted, port.Event{Name: factoryworkflow.EventTicketStarted, Issue: issue})
	}, time.Minute)
}

func TestTicket_AC3_開始前にカードを戻されたらdequeueしてDroppedにしカードは動かさない(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	var observed ticket.TicketStatus
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		env.SignalWorkflow(factoryworkflow.SignalWithdraw, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("30"))

	requireCompleted(t, env)
	if observed != ticket.StatusQueued {
		t.Fatalf("status while waiting = %s, want Queued", observed)
	}
	if len(fakes.agent.implements) != 0 {
		t.Fatalf("agent ran while Queued: %+v", fakes.agent.implements)
	}
	if ticketStatus(t, env) != ticket.StatusDropped || !slices.Equal(fakes.engine.dropped, []string{"30"}) {
		t.Fatalf("status = %s, dropped = %v; want Dropped and issue 30 dequeued", ticketStatus(t, env), fakes.engine.dropped)
	}
	if want := []string{"キュー済み"}; !slices.Equal(fakes.board.columns("30"), want) {
		t.Fatalf("board moves = %v, want only %v", fakes.board.columns("30"), want)
	}
}

func TestTicket_AC3_startedで開始しセルのworktreeでagentを動かしてPRをレビューに出す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "OPEN"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "31")
	var observed ticket.TicketStatus
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		fakes.tickets.mu.Lock()
		fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
		fakes.tickets.mu.Unlock()
	}, 2*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("31"))

	requireCompleted(t, env)
	if observed != ticket.StatusInReview {
		t.Fatalf("status after the PR opened = %s, want InReview", observed)
	}
	if len(fakes.agent.implements) != 1 {
		t.Fatalf("implement calls = %+v, want 1", fakes.agent.implements)
	}
	request := fakes.agent.implements[0]
	if request.Workdir != "/project/.paracell/cells/31" || request.Issue != "31" || request.Model != "opus" || request.SessionID == "" {
		t.Fatalf("implement request = %+v", request)
	}
}

func TestTicket_AC3_PRがmergedならengineで終えてDoneになりticket_finishedを発行する(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "32")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("32"))

	requireCompleted(t, env)
	if ticketStatus(t, env) != ticket.StatusDone || !slices.Equal(fakes.engine.finished, []string{"32"}) {
		t.Fatalf("status = %s, finished = %v; want Done and issue 32 finished", ticketStatus(t, env), fakes.engine.finished)
	}
	if want := []string{"dispatch ticket.finished"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestTicket_AC3_PRがclosedならengineで中止してAbandonedになる(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "33")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("33"))

	requireCompleted(t, env)
	if ticketStatus(t, env) != ticket.StatusAbandoned || !slices.Equal(fakes.engine.abandoned, []string{"33"}) {
		t.Fatalf("status = %s, abandoned = %v; want Abandoned and issue 33 abandoned", ticketStatus(t, env), fakes.engine.abandoned)
	}
	if want := []string{"dispatch ticket.finished"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestTicket_AC3_依存でabandonが拒否されたら要対応とコメントを依頼しカードを止めた列に残す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
	fakes.engine.abandonResult = []ticket.AbandonResult{{RejectedReason: "issues 40 modify the files it creates"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "34")
	var observed ticket.TicketStatus
	var reportedBeforeRemoval []failureReport
	var abandonCallsBeforeRemoval int
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		reportedBeforeRemoval = fakes.board.reported()
		fakes.engine.mu.Lock()
		abandonCallsBeforeRemoval = len(fakes.engine.abandoned)
		fakes.engine.mu.Unlock()
		fakes.board.removeLabels("34")
	}, 5*time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("34"))

	requireCompleted(t, env)
	if observed != ticket.StatusInReview {
		t.Fatalf("status after the rejected abandon = %s, want InReview", observed)
	}
	if want := []failureReport{{issue: "34", stage: "PRレビュー中", message: "issues 40 modify the files it creates"}}; !slices.Equal(reportedBeforeRemoval, want) {
		t.Fatalf("failures while labeled = %+v, want %+v", reportedBeforeRemoval, want)
	}
	if abandonCallsBeforeRemoval != 1 {
		t.Fatalf("abandon calls while labeled = %d, want 1", abandonCallsBeforeRemoval)
	}
	if ticketStatus(t, env) != ticket.StatusAbandoned || len(fakes.engine.abandoned) != 2 || len(fakes.board.reported()) != 1 {
		t.Fatalf("status = %s, abandon calls = %v, failures = %+v; want Abandoned after the retry without another comment", ticketStatus(t, env), fakes.engine.abandoned, fakes.board.reported())
	}
	if want := []string{"キュー済み", "実装中", "PRレビュー中", "実装対象外"}; !slices.Equal(fakes.board.columns("34"), want) {
		t.Fatalf("board moves = %v, want %v", fakes.board.columns("34"), want)
	}
}

func TestTicket_AC3_新しいレビューコメントだけをresumeでagentに対応させる(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	comment := ticket.Feedback{ID: "c1", Author: "owner", Body: "rename this"}
	reply := ticket.Feedback{ID: "c2", Author: "owner", Body: ticket.AgentMarker + "\nrenamed"}
	fakes.tickets.reports = []port.PullRequestReport{
		{State: "OPEN"},
		{State: "OPEN", Feedback: []ticket.Feedback{comment}},
		{State: "OPEN", Feedback: []ticket.Feedback{comment, reply}},
		{State: "MERGED", Feedback: []ticket.Feedback{comment, reply}},
	}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "35")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("35"))

	requireCompleted(t, env)
	if len(fakes.agent.resumes) != 1 {
		t.Fatalf("resume calls = %+v, want 1", fakes.agent.resumes)
	}
	resumed := fakes.agent.resumes[0]
	if !slices.Equal(resumed.Feedback, []ticket.Feedback{comment}) || resumed.SessionID != fakes.agent.implements[0].SessionID || resumed.Workdir != "/project/.paracell/cells/35" {
		t.Fatalf("resume request = %+v", resumed)
	}
	if fakes.tickets.reportCalls != 4 || ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("report calls = %d, status = %s; want 4 polls and Done", fakes.tickets.reportCalls, ticketStatus(t, env))
	}
}

func TestTicket_AC3_実装中の指示は実行中のagentをキャンセルし指示を足してresumeする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "36")
	canceled := false
	fakes.agent.onImplement = func(ctx context.Context) error {
		env.SignalWorkflow(factoryworkflow.SignalInstruct, "use the existing helper")
		<-ctx.Done()
		canceled = true
		return ctx.Err()
	}

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("36"))

	requireCompleted(t, env)
	if !canceled {
		t.Fatal("the running agent was not canceled")
	}
	if len(fakes.agent.resumes) != 1 || !slices.Equal(fakes.agent.resumes[0].Instructions, []string{"use the existing helper"}) {
		t.Fatalf("resume calls = %+v, want one with the instruction", fakes.agent.resumes)
	}
	if len(fakes.board.reported()) != 0 || ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("failures = %+v, status = %s; an interrupt is not a failure", fakes.board.reported(), ticketStatus(t, env))
	}
}

func TestTicket_AC1_agentの失敗はactivityのリトライで同じセッションを続け人に渡さない(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	fakes.agent.failures = 2
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "37")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("37"))

	requireCompleted(t, env)
	var attempts []int32
	for _, request := range fakes.agent.implements {
		if request.SessionID != fakes.agent.implements[0].SessionID {
			t.Fatalf("implement requests = %+v, want one session", fakes.agent.implements)
		}
		attempts = append(attempts, request.Attempt)
	}
	if want := []int32{1, 2, 3}; !slices.Equal(attempts, want) || len(fakes.agent.resumes) != 0 {
		t.Fatalf("implement attempts = %v, resume calls = %d; want %v by the activity retry and no resume", attempts, len(fakes.agent.resumes), want)
	}
	if len(fakes.board.reported()) != 0 || ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("failures = %+v, status = %s; want no report and Done", fakes.board.reported(), ticketStatus(t, env))
	}
}

func TestTicket_AC1_agentがリトライでも失敗し続けたらworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	fakes.agent.failures = 10
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "47")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("47"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "agent for issue 47") {
		t.Fatalf("workflow error = %v, want the agent error", err)
	}
	if len(fakes.agent.implements) != 3 || len(fakes.agent.resumes) != 0 {
		t.Fatalf("implement calls = %d, resume calls = %d; want only the 3 attempts of the retry policy", len(fakes.agent.implements), len(fakes.agent.resumes))
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.board.reported())
	}
}

func TestTicket_AC1_agentがPRを作らなければworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "38")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("38"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "without opening a pull request") {
		t.Fatalf("workflow error = %v, want the missing pull request", err)
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.board.reported())
	}
}

func TestTicket_AC3_遷移のたびにSearch_AttributeのTicketStatusを更新する(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "39")
	var recorded []string
	env.OnUpsertTypedSearchAttributes(mock.Anything).Run(func(args mock.Arguments) {
		attributes := args.Get(0).(temporal.SearchAttributes)
		status, _ := attributes.GetKeyword(temporal.NewSearchAttributeKeyKeyword(factoryworkflow.TicketStatusAttribute))
		recorded = append(recorded, status)
	}).Return(nil)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("39"))

	requireCompleted(t, env)
	if want := []string{"Queued", "Implementing", "InReview", "Done"}; !slices.Equal(recorded, want) {
		t.Fatalf("recorded TicketStatus = %v, want %v", recorded, want)
	}
}

func TestTicket_AC3_遷移のたびにボードのStatusを更新する(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "OPEN"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "46")
	var queuedColumns []string
	env.RegisterDelayedCallback(func() {
		queuedColumns = fakes.board.columns("46")
	}, 30*time.Second)
	env.RegisterDelayedCallback(func() {
		fakes.tickets.mu.Lock()
		fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
		fakes.tickets.mu.Unlock()
	}, 2*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("46"))

	requireCompleted(t, env)
	if want := []string{"キュー済み"}; !slices.Equal(queuedColumns, want) {
		t.Fatalf("board moves before the start = %v, want %v", queuedColumns, want)
	}
	if want := []string{"キュー済み", "実装中", "PRレビュー中", "Done"}; !slices.Equal(fakes.board.columns("46"), want) {
		t.Fatalf("board moves = %v, want %v", fakes.board.columns("46"), want)
	}
}

func TestTicket_AC3_ボードの更新に失敗したら要対応にせずworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	fakes.board.moveErrs["48"] = errors.New("gh: missing the project scope")
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("48"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "show issue 48 as キュー済み on the board") || !strings.Contains(err.Error(), "missing the project scope") {
		t.Fatalf("workflow error = %v, want the failed move of issue 48", err)
	}
	if len(fakes.board.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.board.reported())
	}
}

func TestTicket_AC3_開始後に届いたticket_startedは無視する(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "OPEN"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "45")
	var observed ticket.TicketStatus
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		env.SignalWorkflow(factoryworkflow.EventTicketStarted, port.Event{Name: factoryworkflow.EventTicketStarted, Issue: "45"})
	}, 2*time.Minute)
	env.RegisterDelayedCallback(func() {
		fakes.tickets.mu.Lock()
		fakes.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
		fakes.tickets.mu.Unlock()
	}, 3*time.Minute)
	var recorded []string
	env.OnUpsertTypedSearchAttributes(mock.Anything).Run(func(args mock.Arguments) {
		attributes := args.Get(0).(temporal.SearchAttributes)
		status, _ := attributes.GetKeyword(temporal.NewSearchAttributeKeyKeyword(factoryworkflow.TicketStatusAttribute))
		recorded = append(recorded, status)
	}).Return(nil)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("45"))

	requireCompleted(t, env)
	if observed != ticket.StatusInReview {
		t.Fatalf("status when the second ticket.started arrived = %s, want InReview", observed)
	}
	if len(fakes.agent.implements) != 1 {
		t.Fatalf("implement calls = %+v, want 1", fakes.agent.implements)
	}
	if want := []string{"Queued", "Implementing", "InReview", "Abandoned"}; !slices.Equal(recorded, want) {
		t.Fatalf("recorded TicketStatus = %v, want %v", recorded, want)
	}
}

func TestTicket_AC1_portのエラーは人に渡さずに理由を添えてworkflowをエラーにする(t *testing.T) {
	cases := map[string]struct {
		arrange func(fakes factoryFakes)
		reason  string
	}{
		"Cellのディレクトリが読めない": {func(f factoryFakes) { f.engine.workdirErr = errors.New("cell not found") }, "cell not found"},
		"PRを探せない":          {func(f factoryFakes) { f.tickets.lookupErr = errors.New("gh lookup failed") }, "gh lookup failed"},
		"PRの状態が読めない": {func(f factoryFakes) {
			openPullRequest(f)
			f.tickets.reportErr = errors.New("gh report failed")
		}, "gh report failed"},
		"PRの状態が未知": {func(f factoryFakes) {
			openPullRequest(f)
			f.tickets.reports = []port.PullRequestReport{{State: "DRAFT"}}
		}, "DRAFT"},
		"engineで終えられない": {func(f factoryFakes) {
			openPullRequest(f)
			f.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
			f.engine.finishErr = errors.New("done failed")
		}, "done failed"},
		"engineで中止できない": {func(f factoryFakes) {
			openPullRequest(f)
			f.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
			f.engine.abandonErr = errors.New("state is locked")
		}, "state is locked"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fakes := newFakes()
			tc.arrange(fakes)
			env := newEnvironment(t, testSettings(), fakes)
			signalStarted(env, "50")

			env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("50"))

			if !env.IsWorkflowCompleted() {
				t.Fatal("workflow did not complete")
			}
			if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), tc.reason) || !strings.Contains(err.Error(), "50") {
				t.Fatalf("workflow error = %v, want it to mention %q and the issue", err, tc.reason)
			}
			if len(fakes.board.reported()) != 0 {
				t.Fatalf("failures = %+v, want no report", fakes.board.reported())
			}
		})
	}
}

func TestTicket_AC3_要対応の依頼に失敗したらworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
	fakes.engine.abandonResult = []ticket.AbandonResult{{RejectedReason: "issues 40 modify the files it creates"}}
	fakes.board.reportErr = errors.New("gh comment failed")
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "52")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("52"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "report the failure of issue 52") {
		t.Fatalf("workflow error = %v, want the failed report", err)
	}
}

func TestTicket_AC3_レビュー待ち中の指示はすぐresumeでagentに渡す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "53")
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalInstruct, "split the commit")
	}, 2*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("53"))

	requireCompleted(t, env)
	if len(fakes.agent.resumes) != 1 {
		t.Fatalf("resume calls = %+v, want 1", fakes.agent.resumes)
	}
	resumed := fakes.agent.resumes[0]
	if !slices.Equal(resumed.Instructions, []string{"split the commit"}) || len(resumed.Feedback) != 0 {
		t.Fatalf("resume request = %+v, want the instruction without feedback", resumed)
	}
	if fakes.tickets.reportCalls != 1 || ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("report calls = %d, status = %s; want the resume before the first poll and Done", fakes.tickets.reportCalls, ticketStatus(t, env))
	}
}

func TestTicket_AC4_Queuedでnot_plannedならdequeueしてDroppedにし実装対象外にする(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("60"))

	requireCompleted(t, env)
	if ticketStatus(t, env) != ticket.StatusDropped || !slices.Equal(fakes.engine.dropped, []string{"60"}) {
		t.Fatalf("status = %s, dropped = %v; want Dropped and issue 60 dequeued", ticketStatus(t, env), fakes.engine.dropped)
	}
	if want := []string{"キュー済み", "実装対象外"}; !slices.Equal(fakes.board.columns("60"), want) {
		t.Fatalf("board moves = %v, want %v", fakes.board.columns("60"), want)
	}
}

func TestTicket_AC4_Implementingでnot_plannedなら動いているagentを止めてabandonし実装対象外にする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "61")
	var canceled []string
	env.SetOnActivityCanceledListener(func(info *temporalactivity.Info) {
		canceled = append(canceled, info.ActivityType.Name)
	})
	fakes.agent.onImplement = func(ctx context.Context) error {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
		<-ctx.Done()
		return ctx.Err()
	}

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("61"))

	requireCompleted(t, env)
	if !slices.Contains(canceled, "Implement") {
		t.Fatalf("canceled activities = %v, want the running Implement agent canceled", canceled)
	}
	if len(fakes.agent.resumes) != 0 {
		t.Fatalf("resume calls = %d, want the agent not resumed", len(fakes.agent.resumes))
	}
	if ticketStatus(t, env) != ticket.StatusAbandoned || !slices.Equal(fakes.engine.abandoned, []string{"61"}) {
		t.Fatalf("status = %s, abandoned = %v; want Abandoned and issue 61 abandoned", ticketStatus(t, env), fakes.engine.abandoned)
	}
	if want := []string{"キュー済み", "実装中", "実装対象外"}; !slices.Equal(fakes.board.columns("61"), want) {
		t.Fatalf("board moves = %v, want %v", fakes.board.columns("61"), want)
	}
}

func TestTicket_AC4_InReviewでnot_plannedならabandonし実装対象外にする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "OPEN"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "62")
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
	}, 2*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("62"))

	requireCompleted(t, env)
	if ticketStatus(t, env) != ticket.StatusAbandoned || !slices.Equal(fakes.engine.abandoned, []string{"62"}) {
		t.Fatalf("status = %s, abandoned = %v; want Abandoned and issue 62 abandoned", ticketStatus(t, env), fakes.engine.abandoned)
	}
	if want := []string{"キュー済み", "実装中", "PRレビュー中", "実装対象外"}; !slices.Equal(fakes.board.columns("62"), want) {
		t.Fatalf("board moves = %v, want %v", fakes.board.columns("62"), want)
	}
	if want := []string{"dispatch ticket.finished"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestTicket_AC4_Implementingでnot_plannedのabandonが依存で拒否されたらagentを再開せず実装中の列で要対応にする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.engine.abandonResult = []ticket.AbandonResult{{RejectedReason: "issues 40 modify the files it creates"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "63")
	fakes.agent.onImplement = func(ctx context.Context) error {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
		<-ctx.Done()
		return ctx.Err()
	}
	env.RegisterDelayedCallback(func() {
		fakes.board.removeLabels("63")
	}, 5*time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("63"))

	requireCompleted(t, env)
	if want := []failureReport{{issue: "63", stage: "実装中", message: "issues 40 modify the files it creates"}}; !slices.Equal(fakes.board.reported(), want) {
		t.Fatalf("failures = %+v, want %+v", fakes.board.reported(), want)
	}
	if len(fakes.agent.implements) != 1 || len(fakes.agent.resumes) != 0 {
		t.Fatalf("implement calls = %d, resume calls = %d; want the agent not restarted", len(fakes.agent.implements), len(fakes.agent.resumes))
	}
	if ticketStatus(t, env) != ticket.StatusAbandoned || len(fakes.engine.abandoned) != 2 {
		t.Fatalf("status = %s, abandon calls = %v; want Abandoned after the label was removed", ticketStatus(t, env), fakes.engine.abandoned)
	}
}
