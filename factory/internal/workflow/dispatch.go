package workflow

import (
	"github.com/hgsg11/paracell/factory/internal/workflow/event"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Dispatch(ctx workflow.Context, _ event.Event) error {
	triggers := []workflow.ReceiveChannel{
		workflow.GetSignalChannel(ctx, EventTicketFinished),
		workflow.GetSignalChannel(ctx, EventDispatchRequested),
	}
	receivedTriggers(triggers)
	for {
		if err := w.startWaitingTickets(ctx); err != nil {
			return err
		}
		if !receivedTriggers(triggers) {
			return nil
		}
	}
}

func (w Workflows) DispatchTick(ctx workflow.Context) error {
	return publish(ctx, EventDispatchRequested, "")
}

func (w Workflows) startWaitingTickets(ctx workflow.Context) error {
	var running []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.RunningTickets).Get(ctx, &running); err != nil {
		return err
	}
	var started []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.StartedTickets, running).Get(ctx, &started); err != nil {
		return err
	}
	var waiting []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.WaitingTickets, running).Get(ctx, &waiting); err != nil {
		return err
	}
	for _, issue := range started {
		if err := signalRunningTicket(ctx, EventTicketStarted, issue); err != nil {
			return err
		}
	}
	free := w.Settings.MaxImplementing - len(started)
	for _, issue := range waiting {
		if free <= 0 {
			break
		}
		if err := workflow.ExecuteActivity(singleAttemptContext(ctx), activities.StartTicket, issue).Get(ctx, nil); err != nil {
			workflow.GetLogger(ctx).Warn("ticket was not started", "issue", issue, "error", err)
			continue
		}
		free--
		if err := publish(ctx, EventTicketStarted, issue); err != nil {
			return err
		}
	}
	return nil
}

func receivedTriggers(triggers []workflow.ReceiveChannel) bool {
	received := false
	for _, trigger := range triggers {
		var signaled event.Event
		for trigger.ReceiveAsync(&signaled) {
			received = true
		}
	}
	return received
}
