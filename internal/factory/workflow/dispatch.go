package workflow

import (
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Dispatch(ctx workflow.Context, _ port.Event) error {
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
	var registered ticket.RegisteredTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &registered); err != nil {
		return err
	}
	started := registered.StartedIssues()
	for _, issue := range started {
		if err := signalRunningTicket(ctx, EventTicketStarted, issue); err != nil {
			return err
		}
	}
	slots, err := ticket.NewImplementingSlots(w.Settings.MaxImplementing, len(started))
	if err != nil {
		return err
	}
	var failures []error
	for _, issue := range registered.WaitingIssues() {
		if !slots.HasFree() {
			break
		}
		var result ticket.StartResult
		if err := workflow.ExecuteActivity(portContext(ctx), activities.StartTicket, issue).Get(ctx, &result); err != nil {
			failures = append(failures, fmt.Errorf("start ticket %s: %w", issue, err))
			continue
		}
		if !result.HasCell() {
			continue
		}
		slots = slots.Take()
		if err := publish(ctx, EventTicketStarted, issue); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}

func receivedTriggers(triggers []workflow.ReceiveChannel) bool {
	received := false
	for _, trigger := range triggers {
		var event port.Event
		for trigger.ReceiveAsync(&event) {
			received = true
		}
	}
	return received
}
