package workflow

import (
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/factory/domain/port"
	"github.com/hgsg11/paracell/internal/factory/workflow/event"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Dispatch(ctx workflow.Context, _ event.Event) error {
	triggers := []workflow.ReceiveChannel{
		workflow.GetSignalChannel(ctx, EventTicketEnqueued),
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
	var queued port.QueuedTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &queued); err != nil {
		return err
	}
	for _, issue := range queued.Started {
		if err := signalRunningTicket(ctx, EventTicketStarted, issue); err != nil {
			return err
		}
	}
	free := w.Settings.MaxImplementing - len(queued.Started)
	var failures []error
	for _, issue := range queued.Waiting {
		if free <= 0 {
			break
		}
		var result port.StartResult
		if err := workflow.ExecuteActivity(portContext(ctx), activities.StartTicket, issue).Get(ctx, &result); err != nil {
			failures = append(failures, fmt.Errorf("start ticket %s: %w", issue, err))
			continue
		}
		if result == port.StartResultWaiting {
			continue
		}
		free--
		if err := publish(ctx, EventTicketStarted, issue); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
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
