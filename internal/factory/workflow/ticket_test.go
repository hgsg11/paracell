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

func TestTicket_AC3_startedが来るまでQueuedで待ちagentを動かさない(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	var observed ticket.TicketStatus
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		env.SignalWorkflow(factoryworkflow.SignalAbandon, nil)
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

func TestTicket_AC3_依存でabandonが拒否されたらNeedsHumanで人のabandonを待つ(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
	fakes.engine.abandonResult = []ticket.AbandonResult{{RejectedReason: "issues 40 modify the files it creates"}}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "34")
	var observed ticket.TicketStatus
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		env.SignalWorkflow(factoryworkflow.SignalAbandon, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("34"))

	requireCompleted(t, env)
	if observed != ticket.StatusNeedsHuman {
		t.Fatalf("status after the rejected abandon = %s, want NeedsHuman", observed)
	}
	if len(fakes.tickets.helpRequests) != 1 || fakes.tickets.helpRequests[0].reason != "issues 40 modify the files it creates" {
		t.Fatalf("help requests = %+v", fakes.tickets.helpRequests)
	}
	if ticketStatus(t, env) != ticket.StatusAbandoned || len(fakes.engine.abandoned) != 2 {
		t.Fatalf("status = %s, abandon calls = %v; want Abandoned after the second call", ticketStatus(t, env), fakes.engine.abandoned)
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
	if len(fakes.tickets.helpRequests) != 0 || ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("help requests = %+v, status = %s; an interrupt is not a failure", fakes.tickets.helpRequests, ticketStatus(t, env))
	}
}

func TestTicket_AC3_agentが2回失敗したらNeedsHumanで人を待ちretryで再開する(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	fakes.agent.failures = 2
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "37")
	var observed ticket.TicketStatus
	var callsBeforeRetry int
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		callsBeforeRetry = len(fakes.agent.implements) + len(fakes.agent.resumes)
		env.SignalWorkflow(factoryworkflow.SignalRetry, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("37"))

	requireCompleted(t, env)
	if observed != ticket.StatusNeedsHuman || callsBeforeRetry != 2 {
		t.Fatalf("status before retry = %s after %d agent runs, want NeedsHuman after 2", observed, callsBeforeRetry)
	}
	if len(fakes.tickets.helpRequests) != 1 || fakes.tickets.helpRequests[0].issue != "37" {
		t.Fatalf("help requests = %+v, want one for issue 37", fakes.tickets.helpRequests)
	}
	if ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("status after retry = %s, want Done", ticketStatus(t, env))
	}
}

func TestTicket_AC3_agentがPRを作らなければNeedsHumanにする(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "38")
	var observed ticket.TicketStatus
	env.RegisterDelayedCallback(func() {
		observed = ticketStatus(t, env)
		env.SignalWorkflow(factoryworkflow.SignalAbandon, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("38"))

	requireCompleted(t, env)
	if observed != ticket.StatusNeedsHuman || len(fakes.tickets.helpRequests) != 1 {
		t.Fatalf("status = %s, help requests = %+v; want NeedsHuman with one request", observed, fakes.tickets.helpRequests)
	}
	if ticketStatus(t, env) != ticket.StatusAbandoned {
		t.Fatalf("status after abandon = %s, want Abandoned", ticketStatus(t, env))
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

func TestTicket_AC3_portのエラーはNeedsHumanにして理由を添えて人を呼ぶ(t *testing.T) {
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
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fakes := newFakes()
			tc.arrange(fakes)
			env := newEnvironment(t, testSettings(), fakes)
			signalStarted(env, "50")
			var observed ticket.TicketStatus
			env.RegisterDelayedCallback(func() {
				observed = ticketStatus(t, env)
				env.SignalWorkflow(factoryworkflow.SignalAbandon, nil)
			}, time.Hour)

			env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("50"))

			requireCompleted(t, env)
			if observed != ticket.StatusNeedsHuman {
				t.Fatalf("status after the port error = %s, want NeedsHuman", observed)
			}
			if len(fakes.tickets.helpRequests) != 1 || !strings.Contains(fakes.tickets.helpRequests[0].reason, tc.reason) {
				t.Fatalf("help requests = %+v, want one mentioning %q", fakes.tickets.helpRequests, tc.reason)
			}
		})
	}
}

func TestTicket_AC3_NeedsHumanでのabandonが失敗したらNeedsHumanのまま人を呼び直す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "CLOSED"}}
	fakes.engine.abandonErr = errors.New("state is locked")
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "51")
	var afterFailedAbandon ticket.TicketStatus
	var helpBeforeSecondAbandon int
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalAbandon, nil)
	}, time.Hour)
	env.RegisterDelayedCallback(func() {
		afterFailedAbandon = ticketStatus(t, env)
		fakes.tickets.mu.Lock()
		helpBeforeSecondAbandon = len(fakes.tickets.helpRequests)
		fakes.tickets.mu.Unlock()
		fakes.engine.mu.Lock()
		fakes.engine.abandonErr = nil
		fakes.engine.mu.Unlock()
		env.SignalWorkflow(factoryworkflow.SignalAbandon, nil)
	}, 2*time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("51"))

	requireCompleted(t, env)
	if afterFailedAbandon != ticket.StatusNeedsHuman || helpBeforeSecondAbandon != 2 {
		t.Fatalf("after the failed abandon: status = %s, help requests = %d; want NeedsHuman and 2", afterFailedAbandon, helpBeforeSecondAbandon)
	}
	if ticketStatus(t, env) != ticket.StatusAbandoned {
		t.Fatalf("status = %s, want Abandoned", ticketStatus(t, env))
	}
}

func TestTicket_AC3_人を呼ぶコメントに失敗したらworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	fakes.engine.workdirErr = errors.New("cell not found")
	fakes.tickets.helpErr = errors.New("gh comment failed")
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "52")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("52"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "ask for help on issue 52") {
		t.Fatalf("workflow error = %v, want the failed help request", err)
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

func TestTicket_AC3_NeedsHumanで受けた指示は次のresumeに渡す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.tickets.reports = []port.PullRequestReport{{State: "MERGED"}}
	fakes.agent.failures = 2
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "54")
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalInstruct, "use the v2 API")
	}, time.Hour)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalRetry, nil)
	}, 2*time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("54"))

	requireCompleted(t, env)
	if len(fakes.agent.resumes) == 0 {
		t.Fatal("the agent was not resumed after retry")
	}
	if last := fakes.agent.resumes[len(fakes.agent.resumes)-1]; !slices.Equal(last.Instructions, []string{"use the v2 API"}) {
		t.Fatalf("resume after retry = %+v, want the instruction", last)
	}
	if ticketStatus(t, env) != ticket.StatusDone {
		t.Fatalf("status = %s, want Done", ticketStatus(t, env))
	}
}
