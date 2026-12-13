package workflow_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/factory/domain/port"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
	"github.com/hgsg11/paracell/internal/factory/workflow/event"
)

func TestDispatch_AC4_待っているチケットを開始してticket_startedを発行する(t *testing.T) {
	fakes := newFakes()
	fakes.paracell.tickets = []registeredTicket{{issue: "1"}, {issue: "2"}}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{Name: factoryworkflow.EventTicketEnqueued, Issue: "1"})

	requireCompleted(t, env)
	if want := []string{"1", "2"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("started = %v, want %v", fakes.paracell.started, want)
	}
	if want := []string{"ticket-1 ticket.started", "ticket-2 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestDispatch_AC4_engineが待ちと返したチケットはticket_startedを発行せず枠も使わない(t *testing.T) {
	fakes := newFakes()
	fakes.paracell.tickets = []registeredTicket{{issue: "1"}, {issue: "2"}}
	fakes.paracell.startResults["1"] = port.StartResultWaiting
	settings := testSettings()
	settings.MaxImplementing = 1
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if want := []string{"1", "2"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("start calls = %v, want %v", fakes.paracell.started, want)
	}
	if want := []string{"ticket-2 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestDispatch_AC4_maxImplementingに達したら開始しない(t *testing.T) {
	fakes := newFakes()
	fakes.paracell.tickets = []registeredTicket{{issue: "1", started: true}, {issue: "2"}, {issue: "3"}, {issue: "4"}}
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
	fakes.paracell.tickets = []registeredTicket{{issue: "1"}}
	env := newEnvironment(t, testSettings(), fakes)
	fakes.paracell.onStart = func(string) {
		fakes.paracell.register("5")
		env.SignalWorkflow(factoryworkflow.EventTicketFinished, event.Event{Name: factoryworkflow.EventTicketFinished, Issue: "9"})
	}

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if fakes.paracell.queuedCalls != 2 {
		t.Fatalf("QueuedTickets calls = %d, want 2", fakes.paracell.queuedCalls)
	}
	if want := []string{"1", "5"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("started = %v, want %v", fakes.paracell.started, want)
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

func TestDispatch_AC4_開始に失敗したチケットは飛ばしてほかを開始しエラーを返す(t *testing.T) {
	fakes := newFakes()
	fakes.paracell.tickets = []registeredTicket{{issue: "1"}, {issue: "2"}}
	fakes.paracell.startErrs["1"] = errors.New("state is locked")
	settings := testSettings()
	settings.MaxImplementing = 1
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "start ticket 1") || !strings.Contains(err.Error(), "state is locked") {
		t.Fatalf("workflow error = %v, want the failed start of issue 1", err)
	}
	if !slices.Contains(fakes.paracell.started, "2") {
		t.Fatalf("start calls = %v, want issue 2 tried after issue 1 failed", fakes.paracell.started)
	}
	if want := []string{"ticket-2 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestDispatch_AC4_engineが開始済みと返したチケットにもticket_startedを発行し枠を使う(t *testing.T) {
	fakes := newFakes()
	fakes.paracell.tickets = []registeredTicket{{issue: "1"}, {issue: "2"}}
	fakes.paracell.startResults["1"] = port.StartResultAlreadyStarted
	settings := testSettings()
	settings.MaxImplementing = 1
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if want := []string{"1"}; !slices.Equal(fakes.paracell.started, want) {
		t.Fatalf("start calls = %v, want %v", fakes.paracell.started, want)
	}
	if want := []string{"ticket-1 ticket.started"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
}

func TestDispatch_AC4_engineで開始済みのチケットには動いているworkflowだけにticket_startedを送り直す(t *testing.T) {
	fakes := newFakes()
	fakes.paracell.tickets = []registeredTicket{{issue: "1", started: true}, {issue: "2"}}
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
	fakes.paracell.tickets = []registeredTicket{{issue: "1", started: true}, {issue: "2", started: true}, {issue: "3"}}
	settings := testSettings()
	settings.MaxImplementing = 1
	env := newEnvironment(t, settings, fakes)

	env.ExecuteWorkflow(factoryworkflow.DispatchWorkflowName, event.Event{})

	requireCompleted(t, env)
	if len(fakes.paracell.started) != 0 {
		t.Fatalf("start calls = %v, want none", fakes.paracell.started)
	}
}
