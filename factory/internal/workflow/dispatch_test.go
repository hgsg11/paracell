package workflow_test

import (
	"errors"
	"slices"
	"testing"

	factoryworkflow "github.com/hgsg11/paracell/factory/internal/workflow"
	"github.com/hgsg11/paracell/factory/internal/workflow/event"
)

func TestDispatch_AC4_待っているチケットを開始してticket_startedを発行する(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2"}
	fakes.tracker.waiting = []string{"1", "2"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{Name: factoryworkflow.EventDispatchRequested, Issue: "1"})

	requireCompleted(t, env)
	if want := []string{"1", "2"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("started = %v, want %v", fakes.paracell.started, want)
	}
	if want := []string{"ticket-1 ticket.started", "ticket-2 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestDispatch_AC6_動いているチケットの番号でボードの待ちと開始済みを求める(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2", "3"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	for _, query := range []string{"WaitingTickets", "StartedTickets"} {
		if want := []string{"1", "2", "3"}; !slices.Equal(fakes.tracker.argsOf(query), want) {
			t.Fatalf("%s received %v, want %v", query, fakes.tracker.argsOf(query), want)
		}
	}
}

func TestDispatch_AC6_開始に失敗したチケットは飛ばして次を開始し枠を使わずリトライもしない(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2"}
	fakes.tracker.waiting = []string{"1", "2"}
	fakes.paracell.startErrs["1"] = errors.New("exit status 1: ticket 1 waits for ticket 40")
	settings := testSettings()
	settings.MaxImplementing = 1
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if want := []string{"1", "2"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("start calls = %v, want %v with one attempt for issue 1", fakes.paracell.started, want)
	}
	if want := []string{"ticket-2 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if len(fakes.tracker.reported()) != 0 {
		t.Fatalf("failures = %+v, want none for a failed start", fakes.tracker.reported())
	}
}

func TestDispatch_AC6_空き枠は上限から実装中とPRレビュー中の数を引いて数える(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2", "3", "4", "5"}
	fakes.tracker.started = []string{"1", "2"}
	fakes.tracker.waiting = []string{"3", "4", "5"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if want := []string{"3"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("started = %v, want %v", fakes.paracell.started, want)
	}
}

func TestDispatch_AC4_maxImplementingに達したら開始しない(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2", "3", "4"}
	fakes.tracker.started = []string{"1"}
	fakes.tracker.waiting = []string{"2", "3", "4"}
	settings := testSettings()
	settings.MaxImplementing = 2
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if want := []string{"2"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("started = %v, want %v", fakes.paracell.started, want)
	}
}

func TestDispatch_AC4_処理中にsignalが来たら最初から見直してから終了する(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1"}
	fakes.tracker.waiting = []string{"1"}
	env := newEnvironment(t, testSettings(), fakes)
	fakes.paracell.onStart = func(string) {
		fakes.running.setIssues([]string{"1", "5"})
		fakes.tracker.moveOnBoard([]string{"5"}, []string{"1"})
		env.SignalWorkflow(factoryworkflow.EventTicketFinished, event.Event{Name: factoryworkflow.EventTicketFinished, Issue: "9"})
	}

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if fakes.running.listCalls() != 2 {
		t.Fatalf("RunningTickets calls = %d, want 2", fakes.running.listCalls())
	}
	if want := []string{"1", "5"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("started = %v, want %v", fakes.paracell.started, want)
	}
	for _, query := range []string{"WaitingTickets", "StartedTickets"} {
		if want := []string{"1", "5"}; !slices.Equal(fakes.tracker.argsOf(query), want) {
			t.Fatalf("second %s received %v, want %v", query, fakes.tracker.argsOf(query), want)
		}
	}
}

func TestDispatch_AC4_定期実行はdispatch_requestedをdispatchへ発行する(t *testing.T) {
	fakes := newFakes()
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchTickWorkflowName)

	requireCompleted(t, env)
	if want := []string{"dispatch dispatch.requested"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestDispatch_AC4_開始済みのチケットには動いているworkflowだけにticket_startedを送り直す(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2"}
	fakes.tracker.started = []string{"1"}
	fakes.tracker.waiting = []string{"2"}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if want := []string{"2"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("start calls = %v, want %v", fakes.paracell.started, want)
	}
	if want := []string{"ticket-1 ticket.started", "ticket-2 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if want := []string{"", factoryworkflow.TicketWorkflowName}; !slices.Equal(fakes.events.workflowTypes(), want) {
		t.Fatalf("workflow types = %v, want %v; a started ticket must not start a new workflow", fakes.events.workflowTypes(), want)
	}
}

func TestDispatch_AC4_開始済みがmaxImplementingを超えていたら開始しない(t *testing.T) {
	fakes := newFakes()
	fakes.running.issues = []string{"1", "2", "3"}
	fakes.tracker.started = []string{"1", "2"}
	fakes.tracker.waiting = []string{"3"}
	settings := testSettings()
	settings.MaxImplementing = 1
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if len(fakes.paracell.started) != 0 {
		t.Fatalf("start calls = %v, want none", fakes.paracell.started)
	}
}
