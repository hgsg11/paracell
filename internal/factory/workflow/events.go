package workflow

import (
	"github.com/hgsg11/paracell/internal/factory/port"
	"go.temporal.io/sdk/workflow"
)

func deliveries(event port.Event) []port.Delivery {
	ticketTarget := port.Delivery{WorkflowID: TicketWorkflowID(event.Issue), WorkflowType: TicketWorkflowName, Signal: event.Name, Event: event}
	dispatchTarget := port.Delivery{WorkflowID: DispatchWorkflowID, WorkflowType: DispatchWorkflowName, Signal: event.Name, Event: event}
	switch event.Name {
	case EventTicketEnqueued:
		return []port.Delivery{ticketTarget, dispatchTarget}
	case EventTicketStarted:
		return []port.Delivery{ticketTarget}
	case EventTicketFinished, EventDispatchRequested:
		return []port.Delivery{dispatchTarget}
	default:
		return nil
	}
}

func publish(ctx workflow.Context, name string, issue string) error {
	return workflow.ExecuteActivity(portContext(ctx), activities.Publish, deliveries(port.Event{Name: name, Issue: issue})).Get(ctx, nil)
}

func signalRunningTicket(ctx workflow.Context, name string, issue string) error {
	event := port.Event{Name: name, Issue: issue}
	delivery := port.Delivery{WorkflowID: TicketWorkflowID(issue), Signal: name, Event: event}
	return workflow.ExecuteActivity(portContext(ctx), activities.Publish, []port.Delivery{delivery}).Get(ctx, nil)
}
