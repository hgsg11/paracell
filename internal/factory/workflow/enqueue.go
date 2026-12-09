package workflow

import (
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Enqueue(ctx workflow.Context) error {
	var issues ticket.Issues
	if err := workflow.ExecuteActivity(portContext(ctx), activities.SelectedIssues).Get(ctx, &issues); err != nil {
		return err
	}
	var registered ticket.RegisteredTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &registered); err != nil {
		return err
	}
	for _, issue := range issues.QueueCandidates(registered, w.Settings.FailedLabel) {
		if err := enqueueIssue(ctx, issue.Number); err != nil {
			return err
		}
	}
	return nil
}

func enqueueIssue(ctx workflow.Context, issue string) error {
	queueErr := workflow.ExecuteActivity(agentContext(ctx), activities.QueueTicket, issue).Get(ctx, nil)
	var registered ticket.RegisteredTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &registered); err != nil {
		return err
	}
	if registered.Contains(issue) {
		return publish(ctx, EventTicketEnqueued, issue)
	}
	agentError := ""
	if queueErr != nil {
		agentError = queueErr.Error()
	}
	return workflow.ExecuteActivity(portContext(ctx), activities.ReportQueueRejected, issue, agentError).Get(ctx, nil)
}
