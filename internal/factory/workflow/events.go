package workflow

import (
	"github.com/hgsg11/paracell/internal/factory/workflow/event"
	"go.temporal.io/sdk/workflow"
)

func deliveries(published event.Event) []event.Delivery {
	ticketTarget := event.Delivery{WorkflowID: TicketWorkflowID(published.Issue), WorkflowType: TicketWorkflowName, Signal: published.Name, Event: published}
	dispatchTarget := event.Delivery{WorkflowID: DispatchWorkflowID, WorkflowType: DispatchWorkflowName, Signal: published.Name, Event: published}
	switch published.Name {
	case EventTicketEnqueued:
		return []event.Delivery{ticketTarget, dispatchTarget}
	case EventTicketStarted:
		return []event.Delivery{ticketTarget}
	case EventTicketFinished, EventDispatchRequested:
		return []event.Delivery{dispatchTarget}
	default:
		return nil
	}
}

func publish(ctx workflow.Context, name string, issue string) error {
	return workflow.ExecuteActivity(portContext(ctx), activities.Publish, deliveries(event.Event{Name: name, Issue: issue})).Get(ctx, nil)
}

func signalRunningTicket(ctx workflow.Context, name string, issue string) error {
	delivery := event.Delivery{WorkflowID: TicketWorkflowID(issue), Signal: name, Event: event.Event{Name: name, Issue: issue}}
	return workflow.ExecuteActivity(portContext(ctx), activities.Publish, []event.Delivery{delivery}).Get(ctx, nil)
}
