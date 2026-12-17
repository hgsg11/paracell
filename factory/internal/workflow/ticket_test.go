package workflow_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/factory/internal/domain/port"
	factoryworkflow "github.com/hgsg11/paracell/factory/internal/workflow"
	"github.com/hgsg11/paracell/factory/internal/workflow/event"
	temporalactivity "go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
)

func enqueuedEvent(issue string) event.Event {
	return event.Event{Name: factoryworkflow.EventTicketEnqueued, Issue: issue}
}

func openPullRequest(fakes factoryFakes) {
	fakes.codeReview.lookup = port.PullRequestLookup{Found: true, Number: 77}
}

func signalStarted(env *testsuite.TestWorkflowEnvironment, issue string) {
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.EventTicketStarted, event.Event{Name: factoryworkflow.EventTicketStarted, Issue: issue})
	}, time.Minute)
}

func TestTicket_AC4_正常に進むとMarkQueuedからMarkDoneまでをこの順に呼ぶ(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestOpen}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "31")
	var beforeStart, inReview []string
	env.RegisterDelayedCallback(func() {
		beforeStart = fakes.tracker.statuses("31")
	}, 30*time.Second)
	env.RegisterDelayedCallback(func() {
		inReview = fakes.tracker.statuses("31")
		fakes.codeReview.setStates(port.PullRequestMerged)
	}, 2*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("31"))

	requireCompleted(t, env)
	if want := []string{"Queued"}; !slices.Equal(beforeStart, want) {
		t.Fatalf("marks before the start = %v, want %v", beforeStart, want)
	}
	if want := []string{"Queued", "Implementing", "InReview"}; !slices.Equal(inReview, want) {
		t.Fatalf("marks after the PR opened = %v, want %v", inReview, want)
	}
	if want := []string{"Queued", "Implementing", "InReview", "Done"}; !slices.Equal(fakes.tracker.statuses("31"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("31"), want)
	}
	if len(fakes.agent.implements) != 1 {
		t.Fatalf("implement calls = %+v, want 1", fakes.agent.implements)
	}
	request := fakes.agent.implements[0]
	if request.Workdir != "/project/.paracell/cells/31" || request.Issue != "31" || request.Model != "opus" || request.SessionID == "" {
		t.Fatalf("implement request = %+v", request)
	}
	if !slices.Equal(fakes.paracell.finished, []string{"31"}) {
		t.Fatalf("finished = %v, want issue 31 finished", fakes.paracell.finished)
	}
	if want := []string{"dispatch dispatch.requested", "dispatch ticket.finished"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestTicket_AC4_Queuedでwithdrawを受けたらDropTicketだけを呼びMarkを呼ばない(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalWithdraw, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("30"))

	requireCompleted(t, env)
	if len(fakes.agent.implements) != 0 {
		t.Fatalf("agent ran while Queued: %+v", fakes.agent.implements)
	}
	if !slices.Equal(fakes.paracell.dropped, []string{"30"}) {
		t.Fatalf("dropped = %v, want issue 30 dequeued", fakes.paracell.dropped)
	}
	if want := []string{"Queued"}; !slices.Equal(fakes.tracker.statuses("30"), want) {
		t.Fatalf("marks = %v, want only %v from the enqueue", fakes.tracker.statuses("30"), want)
	}
}

func TestTicket_AC4_Queuedでnot_plannedを受けたらDropTicketとMarkNotPlannedを呼ぶ(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
	}, time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("60"))

	requireCompleted(t, env)
	if !slices.Equal(fakes.paracell.dropped, []string{"60"}) || len(fakes.paracell.abandoned) != 0 {
		t.Fatalf("dropped = %v, abandoned = %v; want issue 60 dequeued only", fakes.paracell.dropped, fakes.paracell.abandoned)
	}
	if want := []string{"Queued", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("60"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("60"), want)
	}
}

func TestTicket_AC4_PRがCLOSEDならabandonしてMarkNotPlannedを呼ぶ(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestClosed}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "33")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("33"))

	requireCompleted(t, env)
	if !slices.Equal(fakes.paracell.abandoned, []string{"33"}) || len(fakes.paracell.finished) != 0 {
		t.Fatalf("abandoned = %v, finished = %v; want issue 33 abandoned", fakes.paracell.abandoned, fakes.paracell.finished)
	}
	if want := []string{"Queued", "Implementing", "InReview", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("33"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("33"), want)
	}
	if want := []string{"dispatch dispatch.requested", "dispatch ticket.finished"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestTicket_AC7_中止に失敗したらその内容でReportFailureを1回呼び実装対象外にせずHasFailureがfalseになってからやり直す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestClosed}
	fakes.paracell.abandonErrs = []error{errors.New("issues 40 modify the files it creates")}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "34")
	var reportedBeforeClear []failureReport
	var abandonCallsBeforeClear int
	var marksBeforeClear []string
	env.RegisterDelayedCallback(func() {
		reportedBeforeClear = fakes.tracker.reported()
		abandonCallsBeforeClear = fakes.paracell.abandonCalls()
		marksBeforeClear = fakes.tracker.statuses("34")
		fakes.tracker.clearFailure("34")
	}, 5*time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("34"))

	requireCompleted(t, env)
	if want := []failureReport{{issue: "34", message: "issues 40 modify the files it creates"}}; !slices.Equal(reportedBeforeClear, want) {
		t.Fatalf("failures while labeled = %+v, want %+v", reportedBeforeClear, want)
	}
	if abandonCallsBeforeClear != 1 {
		t.Fatalf("abandon calls while labeled = %d, want 1", abandonCallsBeforeClear)
	}
	if want := []string{"Queued", "Implementing", "InReview"}; !slices.Equal(marksBeforeClear, want) {
		t.Fatalf("marks while labeled = %v, want the card left at %v", marksBeforeClear, want)
	}
	if fakes.tracker.hasFailureCalls < 2 {
		t.Fatalf("HasFailure calls = %d, want polls until the label is removed", fakes.tracker.hasFailureCalls)
	}
	if len(fakes.paracell.abandoned) != 2 || len(fakes.tracker.reported()) != 1 {
		t.Fatalf("abandon calls = %v, failures = %+v; want a retry without another report", fakes.paracell.abandoned, fakes.tracker.reported())
	}
	if want := []string{"Queued", "Implementing", "InReview", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("34"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("34"), want)
	}
}

func TestTicket_AC7_依存以外の理由で中止に失敗しても標準エラーの内容で失敗を報告しリトライしない(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestClosed}
	fakes.paracell.abandonErrs = []error{errors.New("paracell abandon 54: exit status 1: state is locked")}
	fakes.tracker.hasFailureErr = errors.New("gh labels failed")
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "54")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("54"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if want := []failureReport{{issue: "54", message: "paracell abandon 54: exit status 1: state is locked"}}; !slices.Equal(fakes.tracker.reported(), want) {
		t.Fatalf("failures = %+v, want %+v", fakes.tracker.reported(), want)
	}
	if want := []string{"54"}; !slices.Equal(fakes.paracell.abandoned, want) {
		t.Fatalf("abandon calls = %v, want one attempt", fakes.paracell.abandoned)
	}
	if want := []string{"Queued", "Implementing", "InReview"}; !slices.Equal(fakes.tracker.statuses("54"), want) {
		t.Fatalf("marks = %v, want the card left at %v", fakes.tracker.statuses("54"), want)
	}
}

func TestTicket_AC4_InReviewでPRがOPENのままポーリングを何回過ぎてもagentを再開しない(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestOpen, port.PullRequestOpen, port.PullRequestOpen, port.PullRequestMerged}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "35")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("35"))

	requireCompleted(t, env)
	if len(fakes.agent.resumes) != 0 {
		t.Fatalf("resume calls = %+v, want none while the pull request stays OPEN", fakes.agent.resumes)
	}
	if fakes.codeReview.stateCalls != 4 || !slices.Equal(fakes.paracell.finished, []string{"35"}) {
		t.Fatalf("state calls = %d, finished = %v; want 4 polls and issue 35 finished", fakes.codeReview.stateCalls, fakes.paracell.finished)
	}
}

func TestTicket_AC4_実装中の指示は実行中のagentをキャンセルし指示を足してresumeする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestMerged}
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
	if len(fakes.tracker.reported()) != 0 || !slices.Equal(fakes.paracell.finished, []string{"36"}) {
		t.Fatalf("failures = %+v, finished = %v; an interrupt is not a failure", fakes.tracker.reported(), fakes.paracell.finished)
	}
}

func TestTicket_AC4_agentの失敗はactivityのリトライで同じセッションを続け人に渡さない(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestMerged}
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
	if len(fakes.tracker.reported()) != 0 || !slices.Equal(fakes.paracell.finished, []string{"37"}) {
		t.Fatalf("failures = %+v, finished = %v; want no report and issue 37 finished", fakes.tracker.reported(), fakes.paracell.finished)
	}
}

func TestTicket_AC4_agentがリトライでも失敗し続けたらworkflowをエラーにする(t *testing.T) {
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
	if len(fakes.tracker.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.tracker.reported())
	}
}

func TestTicket_AC4_agentがPRを作らなければworkflowをエラーにする(t *testing.T) {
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
	if len(fakes.tracker.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.tracker.reported())
	}
}

func TestTicket_AC4_Markに失敗したら要対応にせずworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	fakes.tracker.markErrs[mark{issue: "48", status: "Queued"}] = errors.New("gh: missing the project scope")
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("48"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "mark issue 48 as queued on the board") || !strings.Contains(err.Error(), "missing the project scope") {
		t.Fatalf("workflow error = %v, want the failed mark of issue 48", err)
	}
	if len(fakes.tracker.reported()) != 0 {
		t.Fatalf("failures = %+v, want no report", fakes.tracker.reported())
	}
	if len(fakes.events.targets()) != 0 {
		t.Fatalf("deliveries = %v, want no dispatch request while the card is not queued", fakes.events.targets())
	}
}

func TestTicket_AC6_カードをキュー済みにしてからdispatchにdispatch_requestedを送る(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)
	var marksAtRequest []string
	var deliveriesBeforeStart []string
	env.RegisterDelayedCallback(func() {
		marksAtRequest = fakes.tracker.statuses("61")
		deliveriesBeforeStart = fakes.events.targets()
		env.SignalWorkflow(factoryworkflow.SignalWithdraw, nil)
	}, time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("61"))

	requireCompleted(t, env)
	if want := []string{"Queued"}; !slices.Equal(marksAtRequest, want) {
		t.Fatalf("marks when dispatch was requested = %v, want %v", marksAtRequest, want)
	}
	if want := []string{"dispatch dispatch.requested"}; !slices.Equal(deliveriesBeforeStart, want) {
		t.Fatalf("deliveries before the start = %v, want %v", deliveriesBeforeStart, want)
	}
	if want := []string{factoryworkflow.DispatchWorkflowName, factoryworkflow.DispatchWorkflowName}; !slices.Equal(fakes.events.workflowTypes(), want) {
		t.Fatalf("workflow types = %v, want signal-with-start of %v", fakes.events.workflowTypes(), want)
	}
}

func TestTicket_AC4_開始後に届いたticket_startedは無視する(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestOpen}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "45")
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.EventTicketStarted, event.Event{Name: factoryworkflow.EventTicketStarted, Issue: "45"})
	}, 2*time.Minute)
	env.RegisterDelayedCallback(func() {
		fakes.codeReview.setStates(port.PullRequestClosed)
	}, 3*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("45"))

	requireCompleted(t, env)
	if len(fakes.agent.implements) != 1 {
		t.Fatalf("implement calls = %+v, want 1", fakes.agent.implements)
	}
	if want := []string{"Queued", "Implementing", "InReview", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("45"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("45"), want)
	}
}

func TestTicket_AC4_portのエラーは人に渡さずに理由を添えてworkflowをエラーにする(t *testing.T) {
	cases := map[string]struct {
		arrange func(fakes factoryFakes)
		signal  string
		reason  string
	}{
		"開始前に取り下げを受けてdequeueできない": {func(f factoryFakes) { f.paracell.dropErr = errors.New("queue is locked") }, factoryworkflow.SignalWithdraw, "dequeue issue 50"},
		"カードを実装中にできない": {func(f factoryFakes) {
			f.tracker.markErrs[mark{issue: "50", status: "Implementing"}] = errors.New("gh: missing the project scope")
		}, "", "mark issue 50 as implementing on the board"},
		"カードをPRレビュー中にできない": {func(f factoryFakes) {
			openPullRequest(f)
			f.tracker.markErrs[mark{issue: "50", status: "InReview"}] = errors.New("gh: missing the project scope")
		}, "", "mark issue 50 as in review on the board"},
		"カードをDoneにできない": {func(f factoryFakes) {
			openPullRequest(f)
			f.codeReview.states = []port.PullRequestState{port.PullRequestMerged}
			f.tracker.markErrs[mark{issue: "50", status: "Done"}] = errors.New("gh: missing the project scope")
		}, "", "mark issue 50 as done on the board"},
		"カードを実装対象外にできない": {func(f factoryFakes) {
			openPullRequest(f)
			f.codeReview.states = []port.PullRequestState{port.PullRequestClosed}
			f.tracker.markErrs[mark{issue: "50", status: "NotPlanned"}] = errors.New("gh: missing the project scope")
		}, "", "mark issue 50 as not planned on the board"},
		"PRを探せない": {func(f factoryFakes) { f.codeReview.lookupErr = errors.New("gh lookup failed") }, "", "gh lookup failed"},
		"PRの状態が読めない": {func(f factoryFakes) {
			openPullRequest(f)
			f.codeReview.stateErr = errors.New("gh state failed")
		}, "", "gh state failed"},
		"paracellで終えられない": {func(f factoryFakes) {
			openPullRequest(f)
			f.codeReview.states = []port.PullRequestState{port.PullRequestMerged}
			f.paracell.finishErr = errors.New("done failed")
		}, "", "done failed"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fakes := newFakes()
			tc.arrange(fakes)
			env := newEnvironment(t, testSettings(), fakes)
			if tc.signal == "" {
				signalStarted(env, "50")
			} else {
				env.RegisterDelayedCallback(func() {
					env.SignalWorkflow(tc.signal, nil)
				}, time.Minute)
			}

			env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("50"))

			if !env.IsWorkflowCompleted() {
				t.Fatal("workflow did not complete")
			}
			if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), tc.reason) || !strings.Contains(err.Error(), "50") {
				t.Fatalf("workflow error = %v, want it to mention %q and the issue", err, tc.reason)
			}
			if len(fakes.tracker.reported()) != 0 {
				t.Fatalf("failures = %+v, want no report", fakes.tracker.reported())
			}
		})
	}
}

func TestTicket_AC7_中止に失敗した後に要対応ラベルが読めなければReportFailureを重ねずworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestClosed}
	fakes.paracell.abandonErrs = []error{errors.New("issues 40 modify the files it creates")}
	fakes.tracker.hasFailureErr = errors.New("gh labels failed")
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "51")

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("51"))

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "read the failure label of issue 51") || !strings.Contains(err.Error(), "gh labels failed") {
		t.Fatalf("workflow error = %v, want the failed label read of issue 51", err)
	}
	if want := []failureReport{{issue: "51", message: "issues 40 modify the files it creates"}}; !slices.Equal(fakes.tracker.reported(), want) {
		t.Fatalf("failures = %+v, want only the failed abandon %+v", fakes.tracker.reported(), want)
	}
	if want := []string{"Queued", "Implementing", "InReview"}; !slices.Equal(fakes.tracker.statuses("51"), want) {
		t.Fatalf("marks = %v, want the card left at %v", fakes.tracker.statuses("51"), want)
	}
}

func TestTicket_AC4_ReportFailureに失敗したらworkflowをエラーにする(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestClosed}
	fakes.paracell.abandonErrs = []error{errors.New("issues 40 modify the files it creates")}
	fakes.tracker.reportErr = errors.New("gh comment failed")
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

func TestTicket_AC4_レビュー待ち中の指示はすぐresumeでagentに渡す(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestMerged}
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
	want := port.ResumeRequest{Workdir: "/project/.paracell/cells/53", Issue: "53", Model: "opus", SessionID: fakes.agent.implements[0].SessionID, Instructions: []string{"split the commit"}}
	if resumed.Workdir != want.Workdir || resumed.Issue != want.Issue || resumed.Model != want.Model || resumed.SessionID != want.SessionID || !slices.Equal(resumed.Instructions, want.Instructions) {
		t.Fatalf("resume request = %+v, want %+v", resumed, want)
	}
	if fakes.codeReview.stateCalls != 1 || !slices.Equal(fakes.paracell.finished, []string{"53"}) {
		t.Fatalf("state calls = %d, finished = %v; want the resume before the first poll and issue 53 finished", fakes.codeReview.stateCalls, fakes.paracell.finished)
	}
}

func TestTicket_AC4_Implementingでnot_plannedを受けたら動いているagentを止めてabandonしMarkNotPlannedを呼ぶ(t *testing.T) {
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
	if !slices.Equal(fakes.paracell.abandoned, []string{"61"}) {
		t.Fatalf("abandoned = %v, want issue 61 abandoned", fakes.paracell.abandoned)
	}
	if want := []string{"Queued", "Implementing", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("61"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("61"), want)
	}
}

func TestTicket_AC4_InReviewでnot_plannedを受けたらabandonしMarkNotPlannedを呼ぶ(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.codeReview.states = []port.PullRequestState{port.PullRequestOpen}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "62")
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
	}, 2*time.Minute)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("62"))

	requireCompleted(t, env)
	if !slices.Equal(fakes.paracell.abandoned, []string{"62"}) {
		t.Fatalf("abandoned = %v, want issue 62 abandoned", fakes.paracell.abandoned)
	}
	if want := []string{"Queued", "Implementing", "InReview", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("62"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("62"), want)
	}
	if want := []string{"dispatch dispatch.requested", "dispatch ticket.finished"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestTicket_AC7_Implementingでnot_plannedの中止に失敗したらagentを再開せずReportFailureを呼ぶ(t *testing.T) {
	fakes := newFakes()
	openPullRequest(fakes)
	fakes.paracell.abandonErrs = []error{errors.New("issues 40 modify the files it creates")}
	env := newEnvironment(t, testSettings(), fakes)
	signalStarted(env, "63")
	fakes.agent.onImplement = func(ctx context.Context) error {
		env.SignalWorkflow(factoryworkflow.SignalNotPlanned, nil)
		<-ctx.Done()
		return ctx.Err()
	}
	env.RegisterDelayedCallback(func() {
		fakes.tracker.clearFailure("63")
	}, 5*time.Hour)

	env.ExecuteWorkflow(factoryworkflow.TicketWorkflowName, enqueuedEvent("63"))

	requireCompleted(t, env)
	if want := []failureReport{{issue: "63", message: "issues 40 modify the files it creates"}}; !slices.Equal(fakes.tracker.reported(), want) {
		t.Fatalf("failures = %+v, want %+v", fakes.tracker.reported(), want)
	}
	if len(fakes.agent.implements) != 1 || len(fakes.agent.resumes) != 0 {
		t.Fatalf("implement calls = %d, resume calls = %d; want the agent not restarted", len(fakes.agent.implements), len(fakes.agent.resumes))
	}
	if len(fakes.paracell.abandoned) != 2 {
		t.Fatalf("abandon calls = %v, want a retry after the label was removed", fakes.paracell.abandoned)
	}
	if want := []string{"Queued", "Implementing", "NotPlanned"}; !slices.Equal(fakes.tracker.statuses("63"), want) {
		t.Fatalf("marks = %v, want %v", fakes.tracker.statuses("63"), want)
	}
}
